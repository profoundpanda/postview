package app

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/profoundpanda/postview/internal/config"
)

// testInstance runs the whole server in-process. Every host name resolves to it,
// so app and artifact origins behave as they do in production.
type testInstance struct {
	t      *testing.T
	app    *App
	server *httptest.Server
	base   string
}

func newInstance(t *testing.T) *testInstance {
	return newInstanceWith(t, nil)
}

func newInstanceWith(t *testing.T, extra map[string]string) *testInstance {
	t.Helper()
	env := map[string]string{
		"POSTVIEW_BASE_URL":         "http://localhost:4000",
		"POSTVIEW_DATA_DIR":         t.TempDir(),
		"POSTVIEW_DEV_LOGIN":        "true",
		"POSTVIEW_OFFICE_CONVERTER": "off",
	}
	for k, v := range extra {
		env[k] = v
	}
	cfg, err := config.Load(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(func() { srv.Close(); a.Close() })
	return &testInstance{t: t, app: a, server: srv, base: cfg.BaseURL.String()}
}

func (ti *testInstance) client(followRedirects bool) *http.Client {
	jar, _ := cookiejar.New(nil)
	addr := ti.server.Listener.Addr().String()
	c := &http.Client{
		Jar: jar,
		Transport: &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		}},
	}
	if !followRedirects {
		c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	return c
}

func (ti *testInstance) do(c *http.Client, method, rawURL, body string, headers map[string]string) (*http.Response, string) {
	ti.t.Helper()
	req, _ := http.NewRequest(method, rawURL, strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		ti.t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, string(b)
}

func (ti *testInstance) signIn(c *http.Client, email string, setup bool) {
	ti.t.Helper()
	start := ti.base + "/auth/dev/start?next=/"
	if setup {
		token, err := ti.app.accounts.IssueSetupToken(context.Background())
		if err != nil || token == "" {
			ti.t.Fatalf("setup token: %v", err)
		}
		start += "&setup=" + token
	}
	noFollow := *c
	noFollow.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, _ := ti.do(&noFollow, "GET", start, "", nil)
	loginURL, _ := url.Parse(resp.Header.Get("Location"))
	callback := ti.base + "/auth/dev/callback?state=" + url.QueryEscape(loginURL.Query().Get("state")) + "&email=" + url.QueryEscape(email)
	resp, _ = ti.do(&noFollow, "GET", callback, "", nil)
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/" {
		ti.t.Fatalf("sign-in failed: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestEndToEnd(t *testing.T) {
	ti := newInstance(t)
	browser := ti.client(true)
	ti.signIn(browser, "ada@acme.com", true)
	jsonHeaders := map[string]string{"Content-Type": "application/json", "Origin": ti.base}

	_, body := ti.do(browser, "POST", ti.base+"/api/v1/keys", `{"label":"test"}`, jsonHeaders)
	var key struct{ Key string }
	json.Unmarshal([]byte(body), &key)
	if !strings.HasPrefix(key.Key, "pvk_") {
		t.Fatalf("api key: %s", body)
	}

	call := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"publish_artifact","arguments":{"title":"Board Poll","files":[{"path":"index.html","content":"<html><head><title>Poll</title></head><body>vote</body></html>"}]}}}`
	resp, body := ti.do(ti.client(false), "POST", ti.base+"/mcp", call, map[string]string{
		"Authorization": "Bearer " + key.Key, "Content-Type": "application/json", "Accept": "application/json, text/event-stream",
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `\"slug\":\"board-poll\"`) {
		t.Fatalf("mcp publish: %d %s", resp.StatusCode, body)
	}
	artifactURL := "http://board-poll.localhost:4000/"

	resp, _ = ti.do(ti.client(false), "GET", artifactURL, "", map[string]string{"Accept": "text/html"})
	if resp.StatusCode != http.StatusFound || !strings.HasPrefix(resp.Header.Get("Location"), ti.base+"/auth/handoff") {
		t.Fatalf("anonymous visitors should be sent to sign in: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}

	resp, body = ti.do(browser, "GET", artifactURL, "", map[string]string{"Accept": "text/html"})
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `<script src="/_pv/sdk.js"></script>`) || !strings.Contains(body, "vote") {
		t.Fatalf("signed-in member should see the page with the SDK: %d %s", resp.StatusCode, body)
	}

	dataHeaders := map[string]string{"Content-Type": "application/json", "X-Postview": "1"}
	resp, body = ti.do(browser, "POST", artifactURL+"_pv/data/ops", `{"ops":[{"collection":"votes","op":"add","data":{"choice":"tacos"}}]}`, dataHeaders)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"ok":true`) {
		t.Fatalf("data write: %d %s", resp.StatusCode, body)
	}
	resp, _ = ti.do(browser, "POST", artifactURL+"_pv/data/ops", `{"ops":[]}`, map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("writes without the SDK header must be refused, got %d", resp.StatusCode)
	}
	_, body = ti.do(browser, "GET", artifactURL+"_pv/data/snapshot?c=votes", "", nil)
	if !strings.Contains(body, `"choice":"tacos"`) {
		t.Fatalf("snapshot: %s", body)
	}

	ti.do(browser, "POST", ti.base+"/api/v1/invites", `{"email":"bob@acme.com"}`, jsonHeaders)
	bob := ti.client(true)
	ti.signIn(bob, "bob@acme.com", false)
	resp, _ = ti.do(bob, "PATCH", ti.base+"/api/v1/artifacts/board-poll", `{"access":"public"}`, jsonHeaders)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("members must not change access of others' artifacts, got %d", resp.StatusCode)
	}
	resp, _ = ti.do(browser, "PATCH", ti.base+"/api/v1/artifacts/board-poll", `{"access":"public"}`, jsonHeaders)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("owner should change access, got %d", resp.StatusCode)
	}
	resp, _ = ti.do(ti.client(false), "GET", artifactURL, "", map[string]string{"Accept": "text/html"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("public artifacts open without signing in, got %d", resp.StatusCode)
	}
	resp, _ = ti.do(ti.client(false), "POST", artifactURL+"_pv/data/ops", `{"ops":[{"collection":"votes","op":"add","data":{"x":1}}]}`, dataHeaders)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous visitors must not write, got %d", resp.StatusCode)
	}
}
