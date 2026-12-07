package api

import "testing"

func TestSafeNextStaysOnSite(t *testing.T) {
	for next, want := range map[string]string{
		"/a/report?v=2#top":       "/a/report?v=2#top",
		"/oauth/consent?client=x": "/oauth/consent?client=x",
		"":                        "/",
		"https://evil.com":        "/",
		"//evil.com":              "/",
		"/\\evil.com":             "/",
		"/\t/evil.com":            "/",
		"/\n/evil.com":            "/",
		"/\r/evil.com":            "/",
		"/ /evil.com":             "/",
		"javascript:alert(1)":     "/",
		"/..//evil.com":           "/",
		"/.//evil.com":            "/",
		"/%2e%2e//evil.com":       "/",
		"/a/../b":                 "/",
		"/admin/":                 "/admin/",
	} {
		if got := safeNext(next); got != want {
			t.Errorf("safeNext(%q) = %q, want %q", next, got, want)
		}
	}
}
