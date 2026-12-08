// Package content serves artifacts, each from its own origin
// (<slug>.<content-domain>), along with the small runtime they rely on under
// the reserved /_pv/ prefix.
package content

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/profoundpanda/postview/internal/access"
	"github.com/profoundpanda/postview/internal/auth"
	"github.com/profoundpanda/postview/internal/blob"
	"github.com/profoundpanda/postview/internal/config"
	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/mimetype"
	"github.com/profoundpanda/postview/internal/service"
)

// DataHandler serves an artifact's live data endpoints (/_pv/data/*, /_pv/me, /_pv/people).
type DataHandler interface {
	ServeData(w http.ResponseWriter, r *http.Request, a *domain.Artifact, v *domain.Version, p access.Principal)
}

type Deps struct {
	Config    *config.Config
	Artifacts *service.Artifacts
	Blobs     blob.Store
	Handoff   *auth.Handoff
	// Assets holds files served under /_pv/ on every artifact origin (sdk.js, runtime/, viewers/).
	Assets fs.FS
	Data   DataHandler
}

type Server struct{ Deps }

func New(d Deps) *Server { return &Server{Deps: d} }

var versionPath = regexp.MustCompile(`^/v(\d+)(/.*)?$`)

func (s *Server) ServeArtifact(w http.ResponseWriter, r *http.Request, slug string) {
	ctx := r.Context()
	a, err := s.Artifacts.Find(ctx, slug)
	if errors.Is(err, domain.ErrNotFound) {
		notFound(w)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	if a.Slug != slug {
		notFound(w)
		return
	}

	path := r.URL.Path
	if rest, ok := strings.CutPrefix(path, "/_pv/"); ok {
		s.serveReserved(w, r, a, rest)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	number := 0
	if m := versionPath.FindStringSubmatch(path); m != nil {
		number, _ = strconv.Atoi(m[1])
		path = m[2]
		if path == "" {
			http.Redirect(w, r, r.URL.Path+"/", http.StatusMovedPermanently)
			return
		}
	}

	p, err := s.principal(ctx, r, a)
	if err != nil {
		serverError(w, r, err)
		return
	}
	v, err := s.Artifacts.Open(ctx, p, a, number)
	if err != nil {
		s.denied(w, r, a, err)
		return
	}
	s.serveFile(w, r, a, v, path, number)
}

func (s *Server) principal(ctx context.Context, r *http.Request, a *domain.Artifact) (access.Principal, error) {
	p, err := s.Artifacts.Principal(ctx, s.Handoff.Viewer(r, a.Slug))
	if err != nil {
		return p, err
	}
	if a.HasPassword() && s.Handoff.Unlocked(r, a.ID, a.PasswordHash) {
		p.Unlocked = map[string]bool{a.ID: true}
	}
	return p, nil
}

func (s *Server) denied(w http.ResponseWriter, r *http.Request, a *domain.Artifact, err error) {
	wantsHTML := strings.Contains(r.Header.Get("Accept"), "text/html")
	switch {
	case errors.Is(err, service.ErrPasswordRequired):
		if wantsHTML {
			renderPassword(w, http.StatusUnauthorized, a.Title, r.URL.RequestURI(), "")
			return
		}
		http.Error(w, "password required", http.StatusUnauthorized)
	case errors.Is(err, domain.ErrUnauthorized):
		if wantsHTML {
			http.Redirect(w, r, s.loginURL(a, r.URL.RequestURI()), http.StatusFound)
			return
		}
		http.Error(w, "sign-in required", http.StatusUnauthorized)
	case errors.Is(err, domain.ErrNotFound):
		notFound(w)
	case errors.Is(err, domain.ErrForbidden):
		renderMessage(w, http.StatusForbidden, "No access", "You don't have access to this artifact. Ask its owner to share it with you.")
	default:
		serverError(w, r, err)
	}
}

// loginURL sends the visitor through the app origin's sign-in and back here.
func (s *Server) loginURL(a *domain.Artifact, requestURI string) string {
	return s.Config.URL("/auth/handoff?to=" + url.QueryEscape(s.Config.ContentOrigin(a.Slug)+requestURI))
}

func (s *Server) serveFile(w http.ResponseWriter, r *http.Request, a *domain.Artifact, v *domain.Version, path string, pinned int) {
	p := strings.TrimPrefix(path, "/")
	hash, servedPath := resolve(v.Manifest, p, v.Kind == "site")
	if hash == "" {
		notFound(w)
		return
	}
	cacheScope := "private"
	if a.Access == domain.AccessPublic {
		cacheScope = "public"
	}
	etag := `"` + hash + `"`
	w.Header().Set("Cache-Control", cacheScope+", no-cache")
	w.Header().Set("ETag", etag)
	contentType := mimetype.ForPath(servedPath)
	isHTML := strings.HasPrefix(contentType, "text/html")
	if !isHTML && r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	f, size, err := s.Blobs.Open(r.Context(), hash)
	if err != nil {
		serverError(w, r, err)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", contentType)

	if !isHTML {
		http.ServeContent(w, r, "", time.Time{}, f)
		return
	}
	w.Header().Del("ETag")
	if size > 32<<20 {
		io.Copy(w, f)
		return
	}
	body, err := io.ReadAll(f)
	if err != nil {
		serverError(w, r, err)
		return
	}
	body = injectHead(body, pinned)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method != http.MethodHead {
		w.Write(body)
	}
}

// resolve maps a request path to a manifest entry: exact match, directory index,
// extensionless .html, and for sites an index.html fallback for client routing.
func resolve(m domain.Manifest, p string, spa bool) (string, string) {
	if p == "" || strings.HasSuffix(p, "/") {
		p += "index.html"
	}
	if h, ok := m[p]; ok {
		return h, p
	}
	if !strings.Contains(lastSegment(p), ".") {
		for _, alt := range []string{p + "/index.html", p + ".html"} {
			if h, ok := m[alt]; ok {
				return h, alt
			}
		}
		if spa {
			if h, ok := m["index.html"]; ok {
				return h, "index.html"
			}
		}
	}
	return "", ""
}

func lastSegment(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

var (
	headTag = regexp.MustCompile(`(?i)<head(\s[^>]*)?>`)
	doctype = regexp.MustCompile(`(?is)^\s*(<!--.*?-->\s*)*<!doctype[^>]*>`)
)

// injectHead adds the Postview SDK, and for pinned versions a <base> so relative
// URLs resolve inside that version. Without a <head> it goes after any doctype:
// anything before the doctype puts the page in quirks mode.
func injectHead(body []byte, pinned int) []byte {
	inject := `<script src="/_pv/sdk.js"></script>`
	if pinned > 0 {
		inject = `<base href="/v` + strconv.Itoa(pinned) + `/">` + inject
	}
	if loc := headTag.FindIndex(body); loc != nil {
		return bytes.Join([][]byte{body[:loc[1]], []byte(inject), body[loc[1]:]}, nil)
	}
	if loc := doctype.FindIndex(body); loc != nil {
		return bytes.Join([][]byte{body[:loc[1]], []byte(inject), body[loc[1]:]}, nil)
	}
	return append([]byte(inject), body...)
}

func clientIP(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		ip, _, _ := strings.Cut(fwd, ",")
		return strings.TrimSpace(ip)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func serverError(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("content request failed", "host", r.Host, "path", r.URL.Path, "err", err)
	renderMessage(w, http.StatusInternalServerError, "Something went wrong", "Try again in a moment.")
}

func notFound(w http.ResponseWriter) {
	renderMessage(w, http.StatusNotFound, "Not found", "There's nothing at this address. The link may be wrong, or the artifact was deleted.")
}
