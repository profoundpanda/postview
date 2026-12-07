package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/profoundpanda/postview/internal/config"
)

func TestCustomDashboardServesEveryPage(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<p>custom dashboard</p>"), 0o644)
	os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("console.log(1)"), 0o644)

	ti := newInstanceWith(t, map[string]string{"POSTVIEW_DASHBOARD_DIR": dir})
	c := ti.client(false)
	for _, page := range []string{"/", "/login?next=%2F", "/setup?token=x", "/oauth/consent?client_id=x", "/cli/login?code=x", "/upload/abc", "/a/report"} {
		if resp, body := ti.do(c, "GET", ti.base+page, "", nil); resp.StatusCode != 200 || !strings.Contains(body, "custom dashboard") {
			t.Errorf("%s: got %d %q, want the custom index.html", page, resp.StatusCode, body)
		}
	}
	if _, body := ti.do(c, "GET", ti.base+"/assets/app.js", "", nil); body != "console.log(1)" {
		t.Errorf("asset not served from the custom dashboard: %q", body)
	}
	for _, path := range []string{"/api", "/api/", "/api/v1/nope"} {
		if resp, body := ti.do(c, "GET", ti.base+path, "", nil); resp.StatusCode != 404 || !strings.Contains(body, "not_found") {
			t.Errorf("%s should be a JSON 404, got %d %q", path, resp.StatusCode, body)
		}
	}
	if resp, body := ti.do(c, "DELETE", ti.base+"/api/v1/session", "", nil); resp.StatusCode != 404 || !strings.Contains(body, "not_found") {
		t.Errorf("a known path with the wrong method should be a JSON 404, got %d %q", resp.StatusCode, body)
	}
	if resp, _ := ti.do(c, "GET", ti.base+"/api/v1/session", "", nil); resp.StatusCode != 200 {
		t.Errorf("API should still answer with a custom dashboard, got %d", resp.StatusCode)
	}
}

func TestCustomDashboardHidesDotfilesAndEscapes(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.txt")
	os.WriteFile(outside, []byte("outside secret"), 0o644)
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<p>custom dashboard</p>"), 0o644)
	os.WriteFile(filepath.Join(dir, ".env"), []byte("TOKEN=dotfile secret"), 0o644)
	os.MkdirAll(filepath.Join(dir, ".git"), 0o755)
	os.WriteFile(filepath.Join(dir, ".git", "config"), []byte("git secret"), 0o644)
	if err := os.Symlink(outside, filepath.Join(dir, "linked.txt")); err != nil {
		t.Fatal(err)
	}
	os.Symlink(".env", filepath.Join(dir, "config.json"))
	os.MkdirAll(filepath.Join(dir, "real"), 0o755)
	os.WriteFile(filepath.Join(dir, "real", ".hidden"), []byte("nested secret"), 0o644)
	os.Symlink("real", filepath.Join(dir, "alias"))

	ti := newInstanceWith(t, map[string]string{"POSTVIEW_DASHBOARD_DIR": dir})
	c := ti.client(false)
	for _, path := range []string{"/.env", "/.git/config", "/linked.txt", "/%2e%2e/secret.txt", "/config.json", "/alias/.hidden", "/real/.hidden"} {
		if _, body := ti.do(c, "GET", ti.base+path, "", nil); strings.Contains(body, "secret") {
			t.Errorf("%s leaked %q", path, body)
		}
	}
}

func TestCustomDashboardNeedsIndex(t *testing.T) {
	cfg, err := config.Load(func(k string) string {
		return map[string]string{
			"POSTVIEW_DATA_DIR":         t.TempDir(),
			"POSTVIEW_OFFICE_CONVERTER": "off",
			"POSTVIEW_DASHBOARD_DIR":    t.TempDir(),
		}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(context.Background(), cfg)
	if err == nil {
		a.Close()
		t.Fatal("a dashboard directory without index.html should be refused")
	}
	if !strings.Contains(err.Error(), "index.html") {
		t.Errorf("error should name index.html: %v", err)
	}
}
