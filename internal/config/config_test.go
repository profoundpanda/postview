package config

import "testing"

func env(m map[string]string) Getenv { return func(k string) string { return m[k] } }

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL.String() != "http://localhost:8080" || cfg.ContentDomain != "localhost:8080" {
		t.Fatalf("unexpected defaults: %s %s", cfg.BaseURL, cfg.ContentDomain)
	}
	if got := cfg.ContentOrigin("deck"); got != "http://deck.localhost:8080" {
		t.Fatalf("content origin = %s", got)
	}
}

func TestLoadRejectsBadValues(t *testing.T) {
	cases := []map[string]string{
		{"POSTVIEW_BASE_URL": "artifacts.example.com"},
		{"POSTVIEW_BASE_URL": "https://example.com/app"},
		{"POSTVIEW_BASE_URL": "https://a.example.com", "POSTVIEW_CONTENT_DOMAIN": "example.com"},
		{"POSTVIEW_BASE_URL": "https://a.example.com", "POSTVIEW_CONTENT_DOMAIN": "x.com", "POSTVIEW_DEV_LOGIN": "true"},
		{"POSTVIEW_DEV_LOGIN": "true", "POSTVIEW_LISTEN": ":8080"},
		{"POSTVIEW_DEV_LOGIN": "true", "POSTVIEW_LISTEN": "0.0.0.0:8080"},
		{"POSTVIEW_ALLOWED_DOMAINS": "deducta"},
		{"POSTVIEW_ALLOWED_DOMAINS": "ada@deducta.ai"},
		{"POSTVIEW_NAME": "A name that is far too long to fit"},
		{"POSTVIEW_NAME": "Two\nlines"},
	}
	for _, c := range cases {
		if _, err := Load(env(c)); err == nil {
			t.Errorf("expected error for %v", c)
		}
	}
}

func TestDevLoginListensOnLoopback(t *testing.T) {
	cfg, err := Load(env(map[string]string{"POSTVIEW_DEV_LOGIN": "true"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ListenAddr != "127.0.0.1:8080" {
		t.Fatalf("dev login should default to a loopback listener, got %q", cfg.ListenAddr)
	}
	if _, err := Load(env(map[string]string{"POSTVIEW_DEV_LOGIN": "true", "POSTVIEW_LISTEN": "[::1]:9000"})); err != nil {
		t.Fatalf("IPv6 loopback should be allowed: %v", err)
	}
}

func TestAllowedDomains(t *testing.T) {
	cfg, err := Load(env(map[string]string{"POSTVIEW_ALLOWED_DOMAINS": " @Deducta.ai, example.com "}))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Secrets().Domains; len(got) != 2 || got[0] != "deducta.ai" || got[1] != "example.com" {
		t.Fatalf("got %v", got)
	}
}

func TestName(t *testing.T) {
	cfg, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Name != "Postview" || cfg.Slug() != "postview" {
		t.Fatalf("default name = %q, slug = %q", cfg.Name, cfg.Slug())
	}
	cfg, err = Load(env(map[string]string{"POSTVIEW_NAME": "Artifact Hub"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Name != "Artifact Hub" || cfg.Slug() != "artifact-hub" {
		t.Fatalf("name = %q, slug = %q", cfg.Name, cfg.Slug())
	}
	for in, want := range map[string]string{"  Deducta's  Hub! ": "deducta-s-hub", "!!!": "postview"} {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}
