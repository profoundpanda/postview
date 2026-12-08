package skill

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
)

// Instance is what the plugin needs to know about the server it connects to.
type Instance struct {
	Name    string // display name, e.g. "Artifact Hub"
	Slug    string
	BaseURL string
	MCPURL  string
	ZipURL  string // where Plugin's zip is served, for the marketplace
	Release string // server version, e.g. "v0.1.1" or "dev"
}

func (in Instance) description() string {
	return "Publish pages, reports, dashboards, decks and apps to " + in.Name + ", your organisation's own publishing server, and share them with your team. Adds the " + in.Name + " connector and a skill that tells Claude when and how to publish."
}

// Plugin builds a Claude plugin bundling the skill and the MCP connector: one folder named after the
// skill holding .claude-plugin/plugin.json, .mcp.json and skills/<name>/SKILL.md. The bytes are the same
// on every call for the same instance, so the marketplace's checksum stays valid.
func Plugin(in Instance) ([]byte, error) {
	name := Name(in.Slug)
	mcp, err := json.MarshalIndent(map[string]any{
		"mcpServers": map[string]any{name: map[string]string{"type": "http", "url": in.MCPURL}},
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	files := []struct {
		path string
		body []byte
	}{
		{".mcp.json", mcp},
		{"skills/" + name + "/SKILL.md", Render(in.Name, in.Slug)},
	}
	manifest, err := json.MarshalIndent(map[string]any{
		"name":        name,
		"displayName": in.Name,
		"version":     pluginVersion(in.Release, mcp, files[1].body),
		"description": in.description(),
		"author":      map[string]string{"name": in.Name, "url": in.BaseURL},
		"license":     "Apache-2.0",
	}, "", "  ")
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(path string, body []byte) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name + "/" + path, Method: zip.Deflate, Modified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			return err
		}
		_, err = w.Write(body)
		return err
	}
	if err := add(".claude-plugin/plugin.json", manifest); err != nil {
		return nil, err
	}
	for _, f := range files {
		if err := add(f.path, f.body); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// pluginVersion is the server's release with a hash of the plugin's contents, so a changed name or URL
// on the same release still reads as a new version to Claude.
func pluginVersion(release string, parts ...[]byte) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write(p)
	}
	v := strings.TrimPrefix(release, "v")
	if v == "" || v == "dev" || !strings.Contains(v, ".") {
		v = "0.0.0-dev"
	}
	return v + "+" + hex.EncodeToString(h.Sum(nil))[:8]
}

// Marketplace is a Claude Code marketplace listing the plugin served at in.ZipURL.
func Marketplace(in Instance, pluginZip []byte) ([]byte, error) {
	name := Name(in.Slug)
	sum := sha256.Sum256(pluginZip)
	version, err := zippedVersion(pluginZip)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(map[string]any{
		"name":        name,
		"description": "The " + in.Name + " plugin, served by " + in.Name + " itself.",
		"owner":       map[string]string{"name": in.Name, "url": in.BaseURL},
		"plugins": []map[string]any{{
			"name":        name,
			"description": in.description(),
			"version":     version,
			"source":      map[string]string{"source": "archive", "url": in.ZipURL, "sha256": hex.EncodeToString(sum[:])},
		}},
	}, "", "  ")
}

func zippedVersion(pluginZip []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(pluginZip), int64(len(pluginZip)))
	if err != nil {
		return "", err
	}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/.claude-plugin/plugin.json") {
			r, err := f.Open()
			if err != nil {
				return "", err
			}
			defer r.Close()
			var m struct {
				Version string `json:"version"`
			}
			if err := json.NewDecoder(r).Decode(&m); err != nil {
				return "", err
			}
			return m.Version, nil
		}
	}
	return "", nil
}
