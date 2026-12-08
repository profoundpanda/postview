// Package store defines the persistence ports used by the service layer.
// Implementations live in sub-packages (sqlite today).
package store

import (
	"context"
	"time"

	"github.com/profoundpanda/postview/internal/domain"
)

type Users interface {
	CreateUser(ctx context.Context, u *domain.User) error
	GetUser(ctx context.Context, id string) (*domain.User, error)
	GetUserByEmail(ctx context.Context, email string) (*domain.User, error)
	ListUsers(ctx context.Context) ([]domain.User, error)
	UpdateUser(ctx context.Context, u *domain.User) error
	CountUsers(ctx context.Context) (int, error)
}

type Identities interface {
	GetIdentity(ctx context.Context, provider, subject string) (*domain.Identity, error)
	CreateIdentity(ctx context.Context, id domain.Identity) error
}

type Session struct {
	TokenHash string
	UserID    string
	CreatedAt time.Time
	ExpiresAt time.Time
}

type Sessions interface {
	CreateSession(ctx context.Context, s Session) error
	GetSession(ctx context.Context, tokenHash string) (*Session, error)
	DeleteSession(ctx context.Context, tokenHash string) error
	DeleteUserSessions(ctx context.Context, userID string) error
	DeleteExpiredSessions(ctx context.Context, now time.Time) error
}

type Invites interface {
	UpsertInvite(ctx context.Context, inv domain.Invite) error
	GetInvite(ctx context.Context, email string) (*domain.Invite, error)
	ListInvites(ctx context.Context) ([]domain.Invite, error)
	DeleteInvite(ctx context.Context, email string) error
}

type Settings interface {
	GetSetting(ctx context.Context, key string) (string, bool, error)
	SetSetting(ctx context.Context, key, value string) error
}

type ArtifactFilter struct {
	OwnerID        string
	IncludeDeleted bool
	OnlyDeleted    bool
	DeletedBefore  *time.Time
	// Search matches every word against the title, link name, description, tags and owner.
	Search string
	// Tags keeps artifacts that have all of these tags.
	Tags []string
}

type Artifacts interface {
	CreateArtifact(ctx context.Context, a *domain.Artifact) error
	GetArtifact(ctx context.Context, id string) (*domain.Artifact, error)
	GetArtifactBySlug(ctx context.Context, slug string) (*domain.Artifact, error)
	ListArtifacts(ctx context.Context, f ArtifactFilter) ([]domain.Artifact, error)
	UpdateArtifact(ctx context.Context, a *domain.Artifact) error
	DeleteArtifact(ctx context.Context, id string) error
	SetArtifactTags(ctx context.Context, artifactID string, tags []string) error
	SlugTaken(ctx context.Context, slug string) (bool, error)
}

type Versions interface {
	CreateVersion(ctx context.Context, v *domain.Version) error
	GetVersion(ctx context.Context, id string) (*domain.Version, error)
	GetVersionByNumber(ctx context.Context, artifactID string, number int) (*domain.Version, error)
	ListVersions(ctx context.Context, artifactID string) ([]domain.Version, error)
	UpdateVersionContent(ctx context.Context, v *domain.Version) error
	MaxVersionNumber(ctx context.Context, artifactID string) (int, error)

	CreateRevision(ctx context.Context, r *domain.Revision) error
	GetRevision(ctx context.Context, id string) (*domain.Revision, error)
	ListRevisions(ctx context.Context, versionID string) ([]domain.Revision, error)
	DeleteRevisionsBefore(ctx context.Context, t time.Time) error
}

type BlobRef struct {
	Hash string
	Size int64
}

type BlobRefs interface {
	AddBlobRefs(ctx context.Context, artifactID string, refs []BlobRef) error
	ArtifactStorageBytes(ctx context.Context, artifactID string) (int64, error)
	BlobReferenced(ctx context.Context, hash string) (bool, error)
}

type APIKeyRecord struct {
	domain.APIKey
	Hash string
}

type APIKeys interface {
	CreateAPIKey(ctx context.Context, k *APIKeyRecord) error
	GetAPIKeyByHash(ctx context.Context, hash string) (*APIKeyRecord, error)
	ListAPIKeys(ctx context.Context, userID string) ([]domain.APIKey, error)
	DeleteAPIKey(ctx context.Context, id string) error
	TouchAPIKey(ctx context.Context, id string, at time.Time) error
}

type OAuthClient struct {
	ID           string    `json:"clientId"`
	SecretHash   string    `json:"-"`
	Name         string    `json:"name"`
	RedirectURIs []string  `json:"redirectUris"`
	CreatedAt    time.Time `json:"createdAt"`
}

type OAuthCode struct {
	CodeHash      string
	ClientID      string
	UserID        string
	RedirectURI   string
	CodeChallenge string
	Resource      string
	Scope         string
	ExpiresAt     time.Time
}

type TokenKind string

const (
	TokenAccess  TokenKind = "access"
	TokenRefresh TokenKind = "refresh"
)

type OAuthToken struct {
	TokenHash string
	Kind      TokenKind
	ClientID  string
	UserID    string
	Scope     string
	Resource  string
	CreatedAt time.Time
	ExpiresAt time.Time
}

type OAuth interface {
	CreateOAuthClient(ctx context.Context, c *OAuthClient) error
	GetOAuthClient(ctx context.Context, id string) (*OAuthClient, error)
	ListOAuthClients(ctx context.Context) ([]OAuthClient, error)
	DeleteOAuthClient(ctx context.Context, id string) error

	CreateOAuthCode(ctx context.Context, c *OAuthCode) error
	TakeOAuthCode(ctx context.Context, codeHash string) (*OAuthCode, error)

	CreateOAuthToken(ctx context.Context, t *OAuthToken) error
	GetOAuthToken(ctx context.Context, tokenHash string) (*OAuthToken, error)
	DeleteOAuthToken(ctx context.Context, tokenHash string) error
	DeleteExpiredOAuth(ctx context.Context, now time.Time) error
}

type AuditFilter struct {
	ActorID  string
	Action   string
	TargetID string
	Before   int64
	Limit    int
}

type Audit interface {
	AppendAudit(ctx context.Context, e *domain.AuditEntry) error
	ListAudit(ctx context.Context, f AuditFilter) ([]domain.AuditEntry, error)
}

type Groups interface {
	// ListGroups returns every group with its member IDs, ordered by name.
	ListGroups(ctx context.Context) ([]domain.Group, error)
	GetGroup(ctx context.Context, id string) (*domain.Group, error)
	CreateGroup(ctx context.Context, g *domain.Group) error
	UpdateGroup(ctx context.Context, g *domain.Group) error
	// DeleteGroup also removes the group's grants.
	DeleteGroup(ctx context.Context, id string) error
	SetGroupMembers(ctx context.Context, groupID string, userIDs []string) error
	SetArtifactGrants(ctx context.Context, artifactID string, grants []domain.Grant) error
}

type Tags interface {
	// ListTags counts only artifacts that aren't archived.
	ListTags(ctx context.Context) ([]domain.Tag, error)
	CreateTag(ctx context.Context, t *domain.Tag) error
	RenameTag(ctx context.Context, from, to string) error
	DeleteTag(ctx context.Context, name string) error
}

type Store interface {
	Users
	Identities
	Sessions
	Invites
	Settings
	Artifacts
	Tags
	Versions
	BlobRefs
	APIKeys
	OAuth
	Audit
	Groups

	// WithTx runs fn inside a single transaction. Nested calls join the outer one.
	WithTx(ctx context.Context, fn func(Store) error) error
	// Snapshot writes a consistent copy of the metadata database to path.
	Snapshot(ctx context.Context, path string) error
	Close() error
}
