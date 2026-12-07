package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/profoundpanda/postview/internal/settings"
)

// DefaultName is the product name shown when POSTVIEW_NAME isn't set.
const DefaultName = "Postview"

// maxNameLength keeps the MCP instructions' first line within the 250 characters
// Codex shows, with the name in it.
const maxNameLength = 30

type Config struct {
	// Name is what people and assistants see this instance called, from POSTVIEW_NAME.
	Name          string
	BaseURL       *url.URL
	ContentDomain string
	DataDir       string
	ListenAddr    string
	// InternalListenAddr serves endpoints meant only for the reverse proxy, such as
	// the on-demand TLS check. Empty disables it.
	InternalListenAddr string
	Secret             string
	DevLogin           bool
	// DashboardDir, from POSTVIEW_DASHBOARD_DIR, serves a custom dashboard build instead
	// of the built-in one. See docs/dashboard.md for the pages it must cover.
	DashboardDir string
	// OfficeConverter is the LibreOffice binary used for deck previews; "off" disables them.
	OfficeConverter string

	GoogleClientID     string
	GoogleClientSecret string
	S3AccessKeyID      string
	S3SecretAccessKey  string
	// AllowedDomains, from POSTVIEW_ALLOWED_DOMAINS, limits sign-in to these email domains.
	AllowedDomains []string
}

func (c *Config) Secrets() settings.Secrets {
	return settings.Secrets{
		Google:            settings.Google{ClientID: c.GoogleClientID, ClientSecret: c.GoogleClientSecret},
		S3AccessKeyID:     c.S3AccessKeyID,
		S3SecretAccessKey: c.S3SecretAccessKey,
		Domains:           c.AllowedDomains,
	}
}

func (c *Config) Secure() bool { return c.BaseURL.Scheme == "https" }

// Slug is Name as an identifier, such as "artifact-hub": the MCP server name and
// the name suggested for connectors and skills.
func (c *Config) Slug() string { return Slugify(c.Name) }

func Slugify(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		} else {
			dash = true
		}
	}
	if b.Len() == 0 {
		return "postview"
	}
	return b.String()
}

func (c *Config) BaseHost() string { return c.BaseURL.Host }

func (c *Config) ContentOrigin(slug string) string {
	return c.BaseURL.Scheme + "://" + slug + "." + c.ContentDomain
}

func (c *Config) URL(path string) string {
	return strings.TrimSuffix(c.BaseURL.String(), "/") + path
}

// IsLocal reports whether the instance only serves loopback hosts, which is the
// one situation where the development sign-in provider may be enabled.
func (c *Config) IsLocal() bool {
	h := c.BaseURL.Hostname()
	return h == "localhost" || h == "127.0.0.1" || strings.HasSuffix(h, ".localhost")
}

type Getenv func(string) string

func FromEnv() (*Config, error) { return Load(os.Getenv) }

func Load(getenv Getenv) (*Config, error) {
	get := func(key, fallback string) string {
		if v := strings.TrimSpace(getenv("POSTVIEW_" + key)); v != "" {
			return v
		}
		return fallback
	}

	rawBase := get("BASE_URL", "http://localhost:8080")
	base, err := url.Parse(strings.TrimSuffix(rawBase, "/"))
	if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") {
		return nil, fmt.Errorf("POSTVIEW_BASE_URL must be an absolute http(s) URL, got %q", rawBase)
	}
	if base.Path != "" {
		return nil, fmt.Errorf("POSTVIEW_BASE_URL must not contain a path, got %q", rawBase)
	}

	contentDomain := get("CONTENT_DOMAIN", defaultContentDomain(base))
	if strings.Contains(contentDomain, "/") {
		return nil, fmt.Errorf("POSTVIEW_CONTENT_DOMAIN must be a bare host, got %q", contentDomain)
	}
	if strings.HasSuffix(strings.ToLower(base.Host), "."+strings.ToLower(contentDomain)) {
		return nil, fmt.Errorf("the base URL host must not be a subdomain of POSTVIEW_CONTENT_DOMAIN, or it would collide with artifact hosts")
	}

	devLogin, _ := strconv.ParseBool(get("DEV_LOGIN", "false"))
	defaultListen := ":8080"
	if devLogin {
		defaultListen = "127.0.0.1:8080"
	}

	name := get("NAME", DefaultName)
	if utf8.RuneCountInString(name) > maxNameLength || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return nil, fmt.Errorf("POSTVIEW_NAME must be one line of at most %d characters, got %q", maxNameLength, name)
	}

	cfg := &Config{
		Name:               name,
		BaseURL:            base,
		ContentDomain:      strings.ToLower(contentDomain),
		DataDir:            get("DATA_DIR", "./data"),
		ListenAddr:         get("LISTEN", defaultListen),
		InternalListenAddr: get("INTERNAL_LISTEN", ""),
		Secret:             get("SECRET", ""),
		DevLogin:           devLogin,
		OfficeConverter:    get("OFFICE_CONVERTER", ""),
		DashboardDir:       get("DASHBOARD_DIR", ""),
		GoogleClientID:     get("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret: get("GOOGLE_CLIENT_SECRET", ""),
		S3AccessKeyID:      get("S3_ACCESS_KEY_ID", ""),
		S3SecretAccessKey:  get("S3_SECRET_ACCESS_KEY", ""),
	}
	if cfg.AllowedDomains, err = parseDomains(get("ALLOWED_DOMAINS", "")); err != nil {
		return nil, err
	}
	if cfg.DevLogin && !cfg.IsLocal() {
		return nil, fmt.Errorf("POSTVIEW_DEV_LOGIN is only allowed when POSTVIEW_BASE_URL is a localhost address")
	}
	// The base URL alone isn't enough: the server routes on the Host header, so a
	// listener on all interfaces would let anyone on the network sign in as anyone.
	if cfg.DevLogin && !loopbackAddr(cfg.ListenAddr) {
		return nil, fmt.Errorf("POSTVIEW_DEV_LOGIN needs POSTVIEW_LISTEN on a loopback address such as 127.0.0.1:8080, got %q", cfg.ListenAddr)
	}
	return cfg, nil
}

func parseDomains(raw string) ([]string, error) {
	out := []string{}
	for _, d := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' }) {
		d = strings.ToLower(strings.TrimPrefix(d, "@"))
		if strings.ContainsAny(d, "/@") || !strings.Contains(d, ".") {
			return nil, fmt.Errorf("POSTVIEW_ALLOWED_DOMAINS must be email domains such as example.com, got %q", d)
		}
		out = append(out, d)
	}
	return out, nil
}

func defaultContentDomain(base *url.URL) string {
	if port := base.Port(); port != "" {
		return "localhost:" + port
	}
	return "localhost"
}

func loopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
