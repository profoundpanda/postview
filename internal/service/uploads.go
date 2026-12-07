package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/profoundpanda/postview/internal/access"
	"github.com/profoundpanda/postview/internal/artifact"
	"github.com/profoundpanda/postview/internal/auth"
	"github.com/profoundpanda/postview/internal/domain"
)

const (
	uploadTTL     = 2 * time.Hour
	uploadLinkTTL = 24 * time.Hour
	maxUploadSize = 512 << 20
)

// Uploads stages files that arrive outside a single API call: files an agent
// uploads with signed URLs or in chunks, and files a person drops on an upload
// link an agent created. Staged state lives in memory and on local disk; it is
// short-lived and safe to lose on restart.
type Uploads struct {
	dir       string
	artifacts *Artifacts
	signer    *auth.Signer
	url       func(path string) string

	mu       sync.Mutex
	sessions map[string]*uploadSession
	links    map[string]*UploadLink
}

type uploadSession struct {
	id      string
	userID  string
	files   []*stagedFile
	expires time.Time
}

type stagedFile struct {
	path string
	tmp  string
	size int64
}

func NewUploads(dir string, artifacts *Artifacts, signer *auth.Signer, url func(string) string) (*Uploads, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	return &Uploads{dir: dir, artifacts: artifacts, signer: signer, url: url, sessions: map[string]*uploadSession{}, links: map[string]*UploadLink{}}, nil
}

type UploadSlot struct {
	Path   string `json:"path"`
	PutURL string `json:"putUrl"`
}

type UploadTicket struct {
	UploadID  string       `json:"uploadId"`
	Files     []UploadSlot `json:"files"`
	ExpiresAt time.Time    `json:"expiresAt"`
}

func (s *Uploads) Begin(p access.Principal, paths []string) (*UploadTicket, error) {
	if !p.Authenticated() {
		return nil, domain.ErrUnauthorized
	}
	if len(paths) == 0 || len(paths) > maxFiles {
		return nil, domain.NewError(domain.ErrInvalid, fmt.Sprintf("list between 1 and %d files", maxFiles))
	}
	sess := &uploadSession{id: auth.RandomToken("up_")[:30], userID: p.UserID(), expires: time.Now().Add(uploadTTL)}
	if err := os.MkdirAll(filepath.Join(s.dir, sess.id), 0o750); err != nil {
		return nil, err
	}
	ticket := &UploadTicket{UploadID: sess.id, ExpiresAt: sess.expires}
	for i, raw := range paths {
		clean, err := artifact.CleanPath(raw)
		if err != nil {
			return nil, err
		}
		sess.files = append(sess.files, &stagedFile{path: clean, tmp: filepath.Join(s.dir, sess.id, strconv.Itoa(i))})
		sig, err := s.signer.Sign("upload", uploadSlot{ID: sess.id, Index: i}, uploadTTL)
		if err != nil {
			return nil, err
		}
		ticket.Files = append(ticket.Files, UploadSlot{Path: clean, PutURL: s.url("/api/v1/uploads/" + sig)})
	}
	s.mu.Lock()
	s.sessions[sess.id] = sess
	s.mu.Unlock()
	return ticket, nil
}

type uploadSlot struct {
	ID    string `json:"i"`
	Index int    `json:"n"`
}

// PutSigned writes a whole file to the slot named by a signed upload URL. The
// signature is the authorization, so sandboxes without credentials can upload.
func (s *Uploads) PutSigned(sig string, body io.Reader) (int64, error) {
	var slot uploadSlot
	if err := s.signer.Verify("upload", sig, &slot); err != nil {
		return 0, domain.NewError(domain.ErrForbidden, "this upload URL is invalid or has expired")
	}
	f, err := s.staged(slot.ID, "", slot.Index, "")
	if err != nil {
		return 0, err
	}
	return writeFile(f.tmp, body, os.O_CREATE|os.O_TRUNC|os.O_WRONLY)
}

// AppendChunk adds data to a staged file, for clients that can only send
// content inside tool calls.
func (s *Uploads) AppendChunk(p access.Principal, uploadID, path string, data []byte) (int64, error) {
	f, err := s.staged(uploadID, p.UserID(), -1, path)
	if err != nil {
		return 0, err
	}
	if _, err := writeFile(f.tmp, bytes.NewReader(data), os.O_CREATE|os.O_APPEND|os.O_WRONLY); err != nil {
		return 0, err
	}
	info, err := os.Stat(f.tmp)
	if err != nil {
		return 0, err
	}
	if info.Size() > maxUploadSize {
		return 0, domain.NewError(domain.ErrTooLarge, "file is larger than 512 MB")
	}
	return info.Size(), nil
}

func (s *Uploads) staged(id, userID string, index int, path string) (*stagedFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok || time.Now().After(sess.expires) {
		return nil, domain.NewError(domain.ErrNotFound, "upload not found or expired; start a new one")
	}
	if userID != "" && sess.userID != userID {
		return nil, domain.ErrForbidden
	}
	for i, f := range sess.files {
		if i == index || (path != "" && f.path == path) {
			return f, nil
		}
	}
	return nil, domain.NewError(domain.ErrInvalid, "that file isn't part of this upload")
}

// Commit publishes every staged file of an upload.
func (s *Uploads) Commit(ctx context.Context, p access.Principal, uploadID string, in PublishInput) (*PublishResult, error) {
	s.mu.Lock()
	sess, ok := s.sessions[uploadID]
	s.mu.Unlock()
	if !ok || sess.userID != p.UserID() {
		return nil, domain.NewError(domain.ErrNotFound, "upload not found or expired; start a new one")
	}
	in.Files = nil
	for _, f := range sess.files {
		file, err := s.storeStaged(ctx, p, f)
		if err != nil {
			return nil, err
		}
		in.Files = append(in.Files, file)
	}
	res, err := s.artifacts.Publish(ctx, p, in)
	if err != nil {
		return nil, err
	}
	s.discard(uploadID)
	return res, nil
}

func (s *Uploads) storeStaged(ctx context.Context, p access.Principal, f *stagedFile) (artifact.File, error) {
	fh, err := os.Open(f.tmp)
	if err != nil {
		return artifact.File{}, domain.NewError(domain.ErrInvalid, f.path+" was never uploaded")
	}
	defer fh.Close()
	h := sha256.New()
	size, err := io.Copy(h, fh)
	if err != nil {
		return artifact.File{}, err
	}
	hash := hex.EncodeToString(h.Sum(nil))
	if _, err := fh.Seek(0, io.SeekStart); err != nil {
		return artifact.File{}, err
	}
	if _, err := s.artifacts.Upload(ctx, p, hash, fh); err != nil {
		return artifact.File{}, err
	}
	return artifact.File{Path: f.path, Hash: hash, Size: size}, nil
}

func (s *Uploads) discard(id string) {
	s.mu.Lock()
	delete(s.sessions, id)
	s.mu.Unlock()
	os.RemoveAll(filepath.Join(s.dir, id))
}

// UploadLink lets a person finish a publish an agent started, by dropping files
// on a dashboard page.
type UploadLink struct {
	ID        string         `json:"id"`
	UserID    string         `json:"-"`
	Options   PublishInput   `json:"options"`
	ExpiresAt time.Time      `json:"expiresAt"`
	Result    *PublishResult `json:"result,omitempty"`
}

func (s *Uploads) CreateLink(ctx context.Context, p access.Principal, opts PublishInput) (*UploadLink, string, error) {
	if !p.Authenticated() {
		return nil, "", domain.ErrUnauthorized
	}
	if opts.Artifact != "" {
		a, err := s.artifacts.Find(ctx, opts.Artifact)
		if err != nil {
			return nil, "", err
		}
		if !s.artifacts.policy.Can(p, access.Write, a) {
			return nil, "", domain.ErrForbidden
		}
	}
	opts.Files = nil
	link := &UploadLink{ID: auth.RandomToken("")[:24], UserID: p.UserID(), Options: opts, ExpiresAt: time.Now().Add(uploadLinkTTL)}
	s.mu.Lock()
	s.links[link.ID] = link
	s.mu.Unlock()
	return link, s.url("/upload/" + link.ID), nil
}

func (s *Uploads) Link(p access.Principal, id string) (*UploadLink, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	link, ok := s.links[id]
	if !ok || time.Now().After(link.ExpiresAt) {
		return nil, domain.NewError(domain.ErrNotFound, "this upload link has expired; ask your assistant for a new one")
	}
	if link.UserID != p.UserID() {
		return nil, domain.NewError(domain.ErrForbidden, "this upload link was created for someone else")
	}
	out := *link
	out.Options.Password = ""
	return &out, nil
}

func (s *Uploads) PublishLink(ctx context.Context, p access.Principal, id string, files []artifact.File) (*PublishResult, error) {
	if _, err := s.Link(p, id); err != nil {
		return nil, err
	}
	s.mu.Lock()
	in := s.links[id].Options
	s.mu.Unlock()
	in.Files = files
	res, err := s.artifacts.Publish(ctx, p, in)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.links[id].Result = res
	s.mu.Unlock()
	return res, nil
}

// Sweep drops expired uploads and links.
func (s *Uploads) Sweep(context.Context) error {
	now := time.Now()
	var expired []string
	s.mu.Lock()
	for id, sess := range s.sessions {
		if now.After(sess.expires) {
			expired = append(expired, id)
		}
	}
	for id, l := range s.links {
		if now.After(l.ExpiresAt) {
			delete(s.links, id)
		}
	}
	s.mu.Unlock()
	for _, id := range expired {
		s.discard(id)
	}
	return nil
}

func writeFile(path string, r io.Reader, flags int) (int64, error) {
	f, err := os.OpenFile(path, flags, 0o640)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, io.LimitReader(r, maxUploadSize+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > maxUploadSize {
		err = domain.NewError(domain.ErrTooLarge, "file is larger than 512 MB")
	}
	return n, err
}
