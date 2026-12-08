package content

import (
	"strings"
	"testing"

	"github.com/profoundpanda/postview/internal/domain"
)

func TestResolve(t *testing.T) {
	m := domain.Manifest{"index.html": "i", "about/index.html": "a", "docs.html": "d", "app.js": "j"}
	cases := map[string]string{"": "i", "about": "a", "about/": "a", "docs": "d", "app.js": "j", "missing.css": ""}
	for p, want := range cases {
		if got, _ := resolve(m, p, false); got != want {
			t.Errorf("%q: got %q want %q", p, got, want)
		}
	}
	if got, _ := resolve(m, "settings/profile", true); got != "i" {
		t.Errorf("spa fallback: got %q", got)
	}
	if got, _ := resolve(m, "settings/profile", false); got != "" {
		t.Errorf("no fallback for non-sites: got %q", got)
	}
}

func TestInjectHead(t *testing.T) {
	out := string(injectHead([]byte(`<html><HEAD lang="x"><title>t</title></head></html>`), 3))
	if !strings.Contains(out, `<HEAD lang="x"><base href="/v3/"><script src="/_pv/sdk.js"></script><title>`) {
		t.Fatalf("got %s", out)
	}
	if out := string(injectHead([]byte(`<p>bare</p>`), 0)); !strings.HasPrefix(out, `<script src="/_pv/sdk.js">`) {
		t.Fatalf("got %s", out)
	}
	for _, page := range []string{"<!DOCTYPE html>\n<body>x</body>", "<!-- made by hand -->\n<!doctype html><p>x</p>"} {
		out := string(injectHead([]byte(page), 0))
		if i, j := strings.Index(strings.ToLower(out), "<!doctype"), strings.Index(out, "/_pv/sdk.js"); i < 0 || j < i {
			t.Errorf("the SDK must come after the doctype, or the page renders in quirks mode: %q", out)
		}
	}
}

func TestSafePath(t *testing.T) {
	for in, want := range map[string]string{"/a?b=1": "/a?b=1", "//evil.com": "/", "https://evil.com/": "/", "relative": "/", "/\\evil": "/"} {
		if got := safePath(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}
