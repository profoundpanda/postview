// Package client talks to a Postview server's HTTP API on behalf of the CLI.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/profoundpanda/postview/internal/bundler"
)

type Client struct {
	Server string
	APIKey string
	HTTP   *http.Client
}

func New(server, apiKey string) *Client {
	return &Client{Server: strings.TrimSuffix(server, "/"), APIKey: apiKey, HTTP: &http.Client{Timeout: 10 * time.Minute}}
}

type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return e.Message }

func (c *Client) do(ctx context.Context, method, path string, body io.Reader, contentType string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.Server+path, body)
	if err != nil {
		return err
	}
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("can't reach %s: %w", c.Server, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		var e struct {
			Message string `json:"message"`
		}
		json.Unmarshal(data, &e)
		if e.Message == "" {
			e.Message = resp.Status
		}
		if resp.StatusCode == http.StatusUnauthorized {
			e.Message += " (run `postview login`)"
		}
		return &APIError{Status: resp.StatusCode, Message: e.Message}
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

func (c *Client) json(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	return c.do(ctx, method, path, body, "application/json", out)
}

type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
	Role  string `json:"role"`
}

func (c *Client) Me(ctx context.Context) (*User, error) {
	var s struct {
		User *User `json:"user"`
	}
	if err := c.json(ctx, http.MethodGet, "/api/v1/session", nil, &s); err != nil {
		return nil, err
	}
	if s.User == nil {
		return nil, &APIError{Status: 401, Message: "not signed in (run `postview login`)"}
	}
	return s.User, nil
}

// PollLogin waits for the browser to approve a CLI login code.
func (c *Client) PollLogin(ctx context.Context, code string) (string, *User, error) {
	for {
		var res struct {
			APIKey string `json:"apiKey"`
			User   *User  `json:"user"`
		}
		if err := c.json(ctx, http.MethodGet, "/api/v1/cli/poll?code="+code, nil, &res); err != nil {
			return "", nil, err
		}
		if res.APIKey != "" {
			return res.APIKey, res.User, nil
		}
		select {
		case <-ctx.Done():
			return "", nil, fmt.Errorf("timed out waiting for approval in the browser")
		case <-time.After(2 * time.Second):
		}
	}
}

type PublishOptions struct {
	Artifact string `json:"artifact,omitempty"`
	Title    string `json:"title,omitempty"`
	Slug     string `json:"slug,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Mode     string `json:"mode,omitempty"`
	Message  string `json:"message,omitempty"`
	Access   string `json:"access,omitempty"`
	Password string `json:"password,omitempty"`
}

type fileRef struct {
	Path string `json:"path"`
	Hash string `json:"hash"`
	Size int64  `json:"size"`
}

type PublishResult struct {
	URL      string `json:"url"`
	Created  bool   `json:"created"`
	Mode     string `json:"mode"`
	Artifact struct {
		Slug   string `json:"slug"`
		Title  string `json:"title"`
		Kind   string `json:"kind"`
		Access string `json:"access"`
	} `json:"artifact"`
	Version struct {
		Number int `json:"number"`
	} `json:"version"`
}

// Publish uploads whatever the server doesn't already have, then publishes.
func (c *Client) Publish(ctx context.Context, files []bundler.FileEntry, opts PublishOptions, progress func(string)) (*PublishResult, error) {
	refs := make([]fileRef, len(files))
	for i, f := range files {
		refs[i] = fileRef{Path: f.RelPath, Hash: f.Hash, Size: f.Size}
	}
	var neg struct {
		Missing []string `json:"missing"`
	}
	if err := c.json(ctx, http.MethodPost, "/api/v1/artifacts/negotiate", map[string]any{"files": refs}, &neg); err != nil {
		return nil, err
	}
	missing := map[string]bool{}
	for _, h := range neg.Missing {
		missing[h] = true
	}
	if err := c.uploadMissing(ctx, files, missing, progress); err != nil {
		return nil, err
	}
	var res PublishResult
	body := struct {
		PublishOptions
		Files []fileRef `json:"files"`
	}{opts, refs}
	if err := c.json(ctx, http.MethodPost, "/api/v1/artifacts/publish", body, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

func (c *Client) uploadMissing(ctx context.Context, files []bundler.FileEntry, missing map[string]bool, progress func(string)) error {
	var todo []bundler.FileEntry
	seen := map[string]bool{}
	for _, f := range files {
		if missing[f.Hash] && !seen[f.Hash] {
			seen[f.Hash] = true
			todo = append(todo, f)
		}
	}
	jobs := make(chan bundler.FileEntry)
	errs := make(chan error, len(todo))
	workers := min(6, len(todo))
	done := 0
	for range workers {
		go func() {
			for f := range jobs {
				errs <- c.uploadFile(ctx, f)
			}
		}()
	}
	go func() {
		for _, f := range todo {
			jobs <- f
		}
		close(jobs)
	}()
	for range todo {
		if err := <-errs; err != nil {
			return err
		}
		done++
		progress(fmt.Sprintf("uploaded %d/%d", done, len(todo)))
	}
	return nil
}

func (c *Client) uploadFile(ctx context.Context, f bundler.FileEntry) error {
	fh, err := os.Open(f.AbsPath)
	if err != nil {
		return err
	}
	defer fh.Close()
	return c.do(ctx, http.MethodPut, "/api/v1/blobs/"+f.Hash, fh, "application/octet-stream", nil)
}

type Artifact struct {
	Slug           string    `json:"slug"`
	Title          string    `json:"title"`
	Kind           string    `json:"kind"`
	Access         string    `json:"access"`
	CurrentVersion int       `json:"currentVersion"`
	UpdatedAt      time.Time `json:"updatedAt"`
	URL            string    `json:"url"`
}

func (c *Client) List(ctx context.Context, mine bool, query string) ([]Artifact, error) {
	path := "/api/v1/artifacts?q=" + url.QueryEscape(query)
	if mine {
		path += "&mine=1"
	}
	var res struct {
		Artifacts []Artifact `json:"artifacts"`
	}
	return res.Artifacts, c.json(ctx, http.MethodGet, path, nil, &res)
}
