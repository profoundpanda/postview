package service

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/profoundpanda/postview/internal/config"
	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/settings"
)

// ProbeSlug is a reserved artifact host used to check wildcard DNS and TLS.
const ProbeSlug = "pv-probe"

type Check struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	OK      bool   `json:"ok"`
	Detail  string `json:"detail,omitempty"`
	Blocker bool   `json:"blocker"`
}

type SetupStatus struct {
	Needed           bool     `json:"needed"`
	Checks           []Check  `json:"checks"`
	GoogleConfigured bool     `json:"googleConfigured"`
	GoogleReady      bool     `json:"googleReady"`
	AllowedDomains   []string `json:"allowedDomains"`
	DomainsPinned    bool     `json:"domainsPinned"`
	RedirectURI      string   `json:"redirectUri"`
}

type Setup struct {
	cfg      *config.Config
	accounts *Accounts
	settings *settings.Service
	client   *http.Client
}

func NewSetup(cfg *config.Config, acc *Accounts, s *settings.Service) *Setup {
	return &Setup{cfg: cfg, accounts: acc, settings: s, client: &http.Client{}}
}

func (s *Setup) Status(ctx context.Context, token string) (*SetupStatus, error) {
	needed, err := s.accounts.SetupNeeded(ctx)
	if err != nil {
		return nil, err
	}
	if !needed {
		return &SetupStatus{Needed: false}, nil
	}
	if err := s.accounts.VerifySetupToken(ctx, token); err != nil {
		return nil, err
	}
	cfg, err := s.settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	return &SetupStatus{
		Needed:           true,
		Checks:           s.runChecks(ctx, cfg),
		GoogleConfigured: cfg.Google.Configured(),
		GoogleReady:      cfg.Google.Configured() || s.cfg.DevLogin,
		AllowedDomains:   cfg.AllowedDomains,
		DomainsPinned:    cfg.DomainsPinned,
		RedirectURI:      s.cfg.URL("/auth/google/callback"),
	}, nil
}

type SetupInput struct {
	Token          string   `json:"token"`
	AllowedDomains []string `json:"allowedDomains"`
}

func (s *Setup) Save(ctx context.Context, in SetupInput) error {
	if err := s.accounts.VerifySetupToken(ctx, in.Token); err != nil {
		return err
	}
	_, err := s.settings.Update(ctx, func(st *settings.Settings) error {
		if in.AllowedDomains != nil {
			domains, err := NormalizeDomains(in.AllowedDomains)
			if err != nil {
				return err
			}
			if st.DomainsPinned && !slices.Equal(domains, st.AllowedDomains) {
				return domain.NewError(domain.ErrInvalid, "the allowed email domains are set by POSTVIEW_ALLOWED_DOMAINS; change it there")
			}
			st.AllowedDomains = domains
		}
		return nil
	})
	return err
}

func NormalizeDomains(in []string) ([]string, error) {
	out := []string{}
	for _, d := range in {
		d = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(d), "@")))
		if d == "" {
			continue
		}
		if strings.ContainsAny(d, " /@") || !strings.Contains(d, ".") {
			return nil, domain.NewError(domain.ErrInvalid, "\""+d+"\" is not an email domain")
		}
		out = append(out, d)
	}
	return out, nil
}

func (s *Setup) runChecks(ctx context.Context, cfg settings.Settings) []Check {
	checks := []Check{s.checkDataDir()}
	checks = append(checks, s.checkURL(ctx, "base", "Dashboard address answers", s.cfg.URL("/healthz"), 4*time.Second))
	// With on-demand TLS the first request to the probe host waits while its
	// certificate is issued, which can take several seconds.
	content := s.checkURL(ctx, "content", "Artifact domain answers (wildcard DNS and TLS)", s.cfg.ContentOrigin(ProbeSlug)+"/healthz", 30*time.Second)
	if !content.OK {
		content.Detail += " (if certificates are issued on first visit, reload in a minute)"
	}
	checks = append(checks, content)
	google := Check{ID: "google", Label: "Google sign-in configured", OK: cfg.Google.Configured() || s.cfg.DevLogin, Blocker: !s.cfg.DevLogin}
	if !google.OK {
		google.Detail = "set POSTVIEW_GOOGLE_CLIENT_ID and POSTVIEW_GOOGLE_CLIENT_SECRET, then restart"
	}
	if s.cfg.DevLogin && !cfg.Google.Configured() {
		google.Detail = "development sign-in is enabled, so Google is optional on this local instance"
	}
	return append(checks, google)
}

func (s *Setup) checkDataDir() Check {
	c := Check{ID: "data", Label: "Data directory is writable", Blocker: true}
	f, err := os.CreateTemp(s.cfg.DataDir, ".write-check-*")
	if err != nil {
		c.Detail = err.Error()
		return c
	}
	f.Close()
	os.Remove(f.Name())
	abs, _ := filepath.Abs(s.cfg.DataDir)
	c.OK, c.Detail = true, abs
	return c
}

// checkURL is advisory: some networks can't reach their own public address from
// inside, so a failure here is reported but does not block setup.
func (s *Setup) checkURL(ctx context.Context, id, label, url string, timeout time.Duration) Check {
	c := Check{ID: id, Label: label, Detail: url}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := s.client.Do(req)
	if err != nil {
		c.Detail = url + ": " + err.Error()
		return c
	}
	resp.Body.Close()
	c.OK = resp.StatusCode == http.StatusOK
	if !c.OK {
		c.Detail = url + ": HTTP " + resp.Status
	}
	return c
}
