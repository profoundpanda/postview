// Package settings holds instance configuration edited in the admin panel. It is
// stored as one JSON document so new fields need no migration.
package settings

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/store"
)

const storageKey = "instance"

type Google struct {
	ClientID     string
	ClientSecret string
}

func (g Google) Configured() bool { return g.ClientID != "" && g.ClientSecret != "" }

type Limits struct {
	MaxUploadMB       int `json:"maxUploadMb"`
	DataMBPerArtifact int `json:"dataMbPerArtifact"`
	DocsPerCollection int `json:"docsPerCollection"`
	DocKB             int `json:"docKb"`
	WritesPerSecond   int `json:"writesPerSecond"`
}

type BackupTarget struct {
	Kind            string `json:"kind"`
	Path            string `json:"path,omitempty"`
	Endpoint        string `json:"endpoint,omitempty"`
	Region          string `json:"region,omitempty"`
	Bucket          string `json:"bucket,omitempty"`
	Prefix          string `json:"prefix,omitempty"`
	AccessKeyID     string `json:"-"`
	SecretAccessKey string `json:"-"`
	PathStyle       bool   `json:"pathStyle,omitempty"`
}

type Backup struct {
	Enabled       bool         `json:"enabled"`
	IntervalHours int          `json:"intervalHours"`
	Retain        int          `json:"retain"`
	Target        BackupTarget `json:"target"`
}

type Settings struct {
	Google         Google   `json:"-"`
	AllowedDomains []string `json:"allowedDomains"`
	// DomainsPinned means AllowedDomains comes from POSTVIEW_ALLOWED_DOMAINS: only
	// those addresses may sign in at all, and the admin panel can't change it.
	DomainsPinned bool               `json:"domainsPinned"`
	DefaultAccess domain.AccessLevel `json:"defaultAccess"`
	SessionDays   int                `json:"sessionDays"`
	Limits        Limits             `json:"limits"`
	Backup        Backup             `json:"backup"`
}

func Defaults() Settings {
	return Settings{
		AllowedDomains: []string{},
		DefaultAccess:  domain.AccessPrivate,
		SessionDays:    30,
		Limits: Limits{
			MaxUploadMB:       100,
			DataMBPerArtifact: 50,
			DocsPerCollection: 10000,
			DocKB:             256,
			WritesPerSecond:   20,
		},
		Backup: Backup{IntervalHours: 24, Retain: 14, Target: BackupTarget{Kind: "dir", Path: "/backups"}},
	}
}

// DomainAllowed reports whether an email's domain may sign in without an invite.
func (s Settings) DomainAllowed(email string) bool {
	at := strings.LastIndex(email, "@")
	if at < 0 {
		return false
	}
	domain := strings.ToLower(email[at+1:])
	for _, d := range s.AllowedDomains {
		if strings.ToLower(strings.TrimSpace(d)) == domain {
			return true
		}
	}
	return false
}

// EmailPermitted reports whether an address may sign in at all. Without pinned
// domains anyone may, subject to invites and the allowed domains.
func (s Settings) EmailPermitted(email string) bool {
	return !s.DomainsPinned || s.DomainAllowed(email)
}

// Secrets come only from the environment. Their fields are excluded from JSON,
// so they are never stored in the database, included in backups or returned by the API.
type Secrets struct {
	Google            Google
	S3AccessKeyID     string
	S3SecretAccessKey string
	// Domains, when set, pins the allowed email domains. It isn't secret, but like
	// the secrets it comes only from the environment.
	Domains []string
}

type Service struct {
	store   store.Settings
	secrets Secrets
	mu      sync.RWMutex
	cached  *Settings
}

func NewService(st store.Settings, sec Secrets) *Service { return &Service{store: st, secrets: sec} }

func (s *Service) Get(ctx context.Context) (Settings, error) {
	s.mu.RLock()
	if s.cached != nil {
		out := s.withSecrets(*s.cached)
		s.mu.RUnlock()
		return out, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	loaded, err := s.load(ctx)
	if err != nil {
		return Settings{}, err
	}
	s.cached = &loaded
	return s.withSecrets(loaded), nil
}

func (s *Service) Update(ctx context.Context, fn func(*Settings) error) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	loaded, err := s.load(ctx)
	if err != nil {
		return Settings{}, err
	}
	current := s.withSecrets(loaded)
	if err := fn(&current); err != nil {
		return Settings{}, err
	}
	if current.DomainsPinned {
		current.AllowedDomains, current.DomainsPinned = loaded.AllowedDomains, false
	}
	raw, err := json.Marshal(current)
	if err != nil {
		return Settings{}, err
	}
	if err := s.store.SetSetting(ctx, storageKey, string(raw)); err != nil {
		return Settings{}, err
	}
	s.cached = &current
	return s.withSecrets(current), nil
}

func (s *Service) load(ctx context.Context) (Settings, error) {
	out := Defaults()
	raw, ok, err := s.store.GetSetting(ctx, storageKey)
	if err != nil || !ok {
		return out, err
	}
	return out, json.Unmarshal([]byte(raw), &out)
}

func (s *Service) withSecrets(in Settings) Settings {
	in.Google = s.secrets.Google
	in.Backup.Target.AccessKeyID = s.secrets.S3AccessKeyID
	in.Backup.Target.SecretAccessKey = s.secrets.S3SecretAccessKey
	if len(s.secrets.Domains) > 0 {
		in.AllowedDomains, in.DomainsPinned = s.secrets.Domains, true
	}
	return in
}
