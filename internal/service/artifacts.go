package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/profoundpanda/postview/internal/access"
	"github.com/profoundpanda/postview/internal/artifact"
	"github.com/profoundpanda/postview/internal/auth"
	"github.com/profoundpanda/postview/internal/blob"
	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/ratelimit"
	"github.com/profoundpanda/postview/internal/settings"
	"github.com/profoundpanda/postview/internal/store"
)

type PublishMode string

const (
	ModeNew       PublishMode = "new"
	ModeOverwrite PublishMode = "overwrite"
)

// StorageGuard refuses writes when the data disk is nearly full.
type StorageGuard interface{ CheckWritable() error }

// DataStore is the part of the app data engine the artifact service needs.
type DataStore interface {
	Delete(ctx context.Context, artifactID string) error
}

type Artifacts struct {
	store      store.Store
	blobs      blob.Store
	kinds      *artifact.Registry
	policy     *access.Policy
	settings   *settings.Service
	audit      *Auditor
	contentURL func(slug string) string
	guard      StorageGuard
	data       DataStore
	sealer     *auth.Sealer

	passwordAttempts            *ratelimit.Limiter
	passwordAttemptsPerArtifact *ratelimit.Limiter
}

type ArtifactsDeps struct {
	Store      store.Store
	Blobs      blob.Store
	Kinds      *artifact.Registry
	Policy     *access.Policy
	Settings   *settings.Service
	Audit      *Auditor
	ContentURL func(slug string) string
	Guard      StorageGuard
	Data       DataStore
	Sealer     *auth.Sealer
}

func NewArtifacts(d ArtifactsDeps) *Artifacts {
	return &Artifacts{
		store: d.Store, blobs: d.Blobs, kinds: d.Kinds, policy: d.Policy, settings: d.Settings, audit: d.Audit,
		contentURL: d.ContentURL, guard: d.Guard, data: d.Data, sealer: d.Sealer,
		passwordAttempts:            ratelimit.New(10, 10*time.Minute),
		passwordAttemptsPerArtifact: ratelimit.New(100, 10*time.Minute),
	}
}

func (s *Artifacts) SetData(d DataStore) { s.data = d }

type Permissions struct {
	CanWrite  bool `json:"canWrite"`
	CanManage bool `json:"canManage"`
}

type Person struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	AvatarURL string `json:"avatarUrl,omitempty"`
}

type ArtifactView struct {
	domain.Artifact
	URL         string      `json:"url"`
	Owner       *Person     `json:"owner,omitempty"`
	Permissions Permissions `json:"permissions"`
	HasPassword bool        `json:"hasPassword"`
	// SharedWith is shown only to those who can manage the artifact.
	SharedWith []Share `json:"sharedWith,omitempty"`
}

// Share is a grant with the name of the person or group it goes to.
type Share struct {
	Type  domain.GrantSubject `json:"type"`
	ID    string              `json:"id"`
	Name  string              `json:"name"`
	Email string              `json:"email,omitempty"`
	Role  domain.GrantRole    `json:"role"`
}

func (s *Artifacts) view(ctx context.Context, p access.Principal, a *domain.Artifact, owners map[string]*Person) *ArtifactView {
	v := &ArtifactView{
		Artifact:    *a,
		URL:         s.contentURL(a.Slug) + "/",
		HasPassword: a.HasPassword(),
		Permissions: Permissions{CanWrite: s.policy.Can(p, access.Write, a), CanManage: s.policy.Can(p, access.Manage, a)},
	}
	if owner, ok := owners[a.OwnerID]; ok {
		v.Owner = owner
	} else if u, err := s.store.GetUser(ctx, a.OwnerID); err == nil {
		v.Owner = personOf(u)
		if owners != nil {
			owners[a.OwnerID] = v.Owner
		}
	}
	if v.Permissions.CanManage && len(a.Grants) > 0 {
		v.SharedWith = s.shares(ctx, a.Grants)
	}
	return v
}

func (s *Artifacts) shares(ctx context.Context, grants []domain.Grant) []Share {
	out := make([]Share, 0, len(grants))
	for _, g := range grants {
		sh := Share{Type: g.Type, ID: g.ID, Role: g.Role}
		switch g.Type {
		case domain.SubjectUser:
			if u, err := s.store.GetUser(ctx, g.ID); err == nil {
				sh.Name, sh.Email = u.Name, u.Email
			}
		case domain.SubjectGroup:
			if gr, err := s.store.GetGroup(ctx, g.ID); err == nil {
				sh.Name = gr.Name
			}
		}
		out = append(out, sh)
	}
	return out
}

// SetGrants replaces who the artifact is shared with, on top of its access level.
func (s *Artifacts) SetGrants(ctx context.Context, p access.Principal, ref string, grants []domain.Grant) (*ArtifactView, error) {
	a, err := s.Find(ctx, ref)
	if err != nil {
		return nil, err
	}
	if !s.policy.Can(p, access.Manage, a) {
		return nil, notVisibleOrForbidden(s.policy, p, a)
	}
	if len(grants) > maxGrants {
		return nil, domain.NewError(domain.ErrInvalid, fmt.Sprintf("an artifact can be shared with at most %d people and groups", maxGrants))
	}
	err = s.store.WithTx(ctx, func(tx store.Store) error {
		cur, err := s.reloadForManage(ctx, tx, p, a.ID)
		if err != nil {
			return err
		}
		a = cur
		clean := []domain.Grant{}
		for _, g := range grants {
			if !g.Role.Valid() {
				return domain.NewError(domain.ErrInvalid, fmt.Sprintf("%q is not a role: use view or write", g.Role))
			}
			switch g.Type {
			case domain.SubjectUser:
				if _, err := tx.GetUser(ctx, g.ID); errors.Is(err, domain.ErrNotFound) {
					return domain.NewError(domain.ErrInvalid, fmt.Sprintf("there is no person with the ID %q", g.ID))
				} else if err != nil {
					return err
				}
				if g.ID == a.OwnerID {
					continue
				}
			case domain.SubjectGroup:
				if _, err := tx.GetGroup(ctx, g.ID); errors.Is(err, domain.ErrNotFound) {
					return domain.NewError(domain.ErrInvalid, fmt.Sprintf("there is no group with the ID %q", g.ID))
				} else if err != nil {
					return err
				}
			default:
				return domain.NewError(domain.ErrInvalid, fmt.Sprintf("%q is not a share type: use user or group", g.Type))
			}
			if i := slices.IndexFunc(clean, func(c domain.Grant) bool { return c.Type == g.Type && c.ID == g.ID }); i >= 0 {
				clean[i].Role = g.Role
				continue
			}
			clean = append(clean, domain.Grant{Type: g.Type, ID: g.ID, Role: g.Role})
		}
		if err := tx.SetArtifactGrants(ctx, a.ID, clean); err != nil {
			return err
		}
		a.Grants = clean
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.audit.Record(ctx, p.User, "artifact.share", "artifact", a.ID, map[string]any{"slug": a.Slug, "grants": a.Grants})
	return s.view(ctx, p, a, nil), nil
}

func notVisibleOrForbidden(policy *access.Policy, p access.Principal, a *domain.Artifact) error {
	if policy.Can(p, access.View, a) {
		return domain.ErrForbidden
	}
	return notVisible(p)
}

func personOf(u *domain.User) *Person {
	return &Person{ID: u.ID, Name: u.Name, Email: u.Email, AvatarURL: u.AvatarURL}
}

// Find looks an artifact up by ID or slug.
func (s *Artifacts) Find(ctx context.Context, ref string) (*domain.Artifact, error) {
	a, err := s.store.GetArtifact(ctx, ref)
	if errors.Is(err, domain.ErrNotFound) {
		a, err = s.store.GetArtifactBySlug(ctx, strings.ToLower(ref))
	}
	if errors.Is(err, domain.ErrNotFound) {
		return nil, domain.NewError(domain.ErrNotFound, fmt.Sprintf("no artifact called %q", ref))
	}
	return a, err
}

func (s *Artifacts) Get(ctx context.Context, p access.Principal, ref string) (*ArtifactView, error) {
	a, err := s.Find(ctx, ref)
	if err != nil {
		return nil, err
	}
	if !s.policy.Can(p, access.View, a) && !s.policy.Can(p, access.Manage, a) {
		return nil, notVisible(p)
	}
	return s.view(ctx, p, a, nil), nil
}

func notVisible(p access.Principal) error {
	if !p.Authenticated() {
		return domain.ErrUnauthorized
	}
	return domain.ErrNotFound
}

type ListFilter struct {
	Mine    bool
	Query   string
	Tags    []string
	Deleted bool
}

func (s *Artifacts) List(ctx context.Context, p access.Principal, f ListFilter) ([]*ArtifactView, error) {
	if !p.Authenticated() {
		return nil, domain.ErrUnauthorized
	}
	filter := store.ArtifactFilter{Search: f.Query, Tags: f.Tags, OnlyDeleted: f.Deleted}
	if f.Mine {
		filter.OwnerID = p.UserID()
	}
	list, err := s.store.ListArtifacts(ctx, filter)
	if err != nil {
		return nil, err
	}
	owners := map[string]*Person{}
	out := []*ArtifactView{}
	action := access.View
	if f.Deleted {
		action = access.Manage
	}
	for i := range list {
		if s.policy.Can(p, action, &list[i]) {
			out = append(out, s.view(ctx, p, &list[i], owners))
		}
	}
	return out, nil
}

// Missing reports which hashes still need uploading before a publish.
func (s *Artifacts) Missing(ctx context.Context, p access.Principal, hashes []string) ([]string, error) {
	if !p.Authenticated() {
		return nil, domain.ErrUnauthorized
	}
	missing := []string{}
	seen := map[string]bool{}
	for _, h := range hashes {
		if seen[h] {
			continue
		}
		seen[h] = true
		if !blob.ValidHash(h) {
			return nil, domain.NewError(domain.ErrInvalid, "file hashes must be lowercase hex sha256")
		}
		ok, err := s.blobs.Exists(ctx, h)
		if err != nil {
			return nil, err
		}
		if !ok {
			missing = append(missing, h)
		}
	}
	return missing, nil
}

func (s *Artifacts) MaxUploadBytes(ctx context.Context) int64 {
	cfg, err := s.settings.Get(ctx)
	if err != nil || cfg.Limits.MaxUploadMB <= 0 {
		return 100 << 20
	}
	return int64(cfg.Limits.MaxUploadMB) << 20
}

func (s *Artifacts) checkWritable() error {
	if s.guard == nil {
		return nil
	}
	return s.guard.CheckWritable()
}

// Upload stores one blob. The content is verified against its hash.
func (s *Artifacts) Upload(ctx context.Context, p access.Principal, hash string, body io.Reader) (int64, error) {
	if !p.Authenticated() {
		return 0, domain.ErrUnauthorized
	}
	if err := s.checkWritable(); err != nil {
		return 0, err
	}
	n, err := s.blobs.Put(ctx, hash, body)
	if errors.Is(err, blob.ErrHashMismatch) {
		return 0, domain.NewError(domain.ErrInvalid, "uploaded content does not match its sha256 hash")
	}
	return n, err
}

type PublishInput struct {
	Artifact        string             `json:"artifact,omitempty"`
	Title           string             `json:"title,omitempty"`
	Description     string             `json:"description,omitempty"`
	Tags            []string           `json:"tags,omitempty"`
	Slug            string             `json:"slug,omitempty"`
	Kind            string             `json:"kind,omitempty"`
	Mode            PublishMode        `json:"mode,omitempty"`
	ExpectedVersion int                `json:"expectedVersion,omitempty"`
	Message         string             `json:"message,omitempty"`
	Access          domain.AccessLevel `json:"access,omitempty"`
	Password        string             `json:"password,omitempty"`
	Files           []artifact.File    `json:"files"`
}

type PublishResult struct {
	Artifact *ArtifactView  `json:"artifact"`
	Version  domain.Version `json:"version"`
	Created  bool           `json:"created"`
	URL      string         `json:"url"`
	Mode     PublishMode    `json:"mode"`
}

func (s *Artifacts) Publish(ctx context.Context, p access.Principal, in PublishInput) (*PublishResult, error) {
	if !p.Authenticated() {
		return nil, domain.ErrUnauthorized
	}
	if err := s.checkWritable(); err != nil {
		return nil, err
	}
	if in.Mode == "" {
		in.Mode = ModeNew
	}
	if in.Mode != ModeNew && in.Mode != ModeOverwrite {
		return nil, domain.NewError(domain.ErrInvalid, `mode must be "new" or "overwrite"`)
	}

	var existing *domain.Artifact
	if in.Artifact != "" {
		a, err := s.Find(ctx, in.Artifact)
		if err != nil {
			return nil, err
		}
		if !s.policy.Can(p, access.Write, a) {
			return nil, domain.NewError(domain.ErrForbidden, "you can view this artifact but not publish to it")
		}
		if (in.Description != "" || in.Tags != nil) && !s.policy.Can(p, access.Manage, a) {
			return nil, domain.NewError(domain.ErrForbidden, "only the owner or an administrator can change this artifact's description or tags")
		}
		existing = a
	}
	description, err := normalizeDescription(in.Description)
	if err != nil {
		return nil, err
	}
	in.Description = description

	files, err := s.prepareFiles(ctx, in.Files)
	if err != nil {
		return nil, err
	}
	kind, err := s.kinds.Resolve(files, in.Kind)
	if err != nil {
		return nil, err
	}
	title := strings.TrimSpace(in.Title)
	if title == "" && existing != nil {
		title = existing.Title
	}
	built, err := kind.Build(ctx, artifact.Input{Title: title, Files: files, Source: blobSource{s.blobs}})
	if err != nil {
		return nil, err
	}
	manifest, refs, err := s.storeOutput(ctx, built)
	if err != nil {
		return nil, err
	}
	if title == "" {
		title = defaultTitle(files)
	}

	var result *PublishResult
	err = s.store.WithTx(ctx, func(tx store.Store) error {
		var err error
		var tags []string
		if in.Tags != nil {
			if tags, err = resolveTags(ctx, tx, in.Tags); err != nil {
				return err
			}
		}
		if existing == nil {
			result, err = s.create(ctx, tx, p, in, title, kind.Name(), manifest, built.DataConfig)
		} else {
			result, err = s.update(ctx, tx, p, existing, in, title, kind.Name(), manifest, built.DataConfig)
		}
		if err != nil {
			return err
		}
		if in.Description != "" && existing != nil {
			a := &result.Artifact.Artifact
			a.Description = in.Description
			if err := tx.UpdateArtifact(ctx, a); err != nil {
				return err
			}
		}
		if tags != nil {
			if err := tx.SetArtifactTags(ctx, result.Artifact.ID, tags); err != nil {
				return err
			}
			result.Artifact.Tags = tags
		}
		return tx.AddBlobRefs(ctx, result.Artifact.ID, refs)
	})
	if err != nil {
		return nil, err
	}
	s.audit.Record(ctx, p.User, "artifact.publish", "artifact", result.Artifact.ID, map[string]any{
		"slug": result.Artifact.Slug, "version": result.Version.Number, "mode": result.Mode, "kind": kind.Name(),
	})
	return result, nil
}

func (s *Artifacts) create(ctx context.Context, tx store.Store, p access.Principal, in PublishInput, title, kind string, manifest domain.Manifest, dataConfig json.RawMessage) (*PublishResult, error) {
	cfg, err := s.settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	level := in.Access
	if level == "" {
		level = cfg.DefaultAccess
	}
	if !level.Valid() {
		return nil, domain.NewError(domain.ErrInvalid, "access must be private, internal_view, internal_write, public_password or public")
	}
	passwordHash, passwordSealed, err := s.passwordFor(level, in.Password, "", "")
	if err != nil {
		return nil, err
	}
	slug := in.Slug
	if slug != "" {
		if err := ValidateSlug(slug); err != nil {
			return nil, err
		}
		if taken, err := tx.SlugTaken(ctx, slug); err != nil {
			return nil, err
		} else if taken {
			return nil, domain.NewError(domain.ErrConflict, fmt.Sprintf("the link name %q is already used", slug))
		}
	} else if slug, err = uniqueSlug(ctx, tx, Slugify(title)); err != nil {
		return nil, err
	}

	now := time.Now()
	a := &domain.Artifact{ID: newID(), Slug: slug, Title: title, Description: in.Description, Tags: []string{}, Kind: kind, OwnerID: p.UserID(), Access: level, PasswordHash: passwordHash, PasswordSealed: passwordSealed, CreatedAt: now, UpdatedAt: now}
	v := &domain.Version{ID: newID(), ArtifactID: a.ID, Number: 1, Kind: kind, Manifest: manifest, DataConfig: dataConfig, Message: in.Message, CreatedBy: p.UserID(), CreatedAt: now, UpdatedAt: now}
	if err := tx.CreateArtifact(ctx, a); err != nil {
		return nil, err
	}
	if err := tx.CreateVersion(ctx, v); err != nil {
		return nil, err
	}
	a.CurrentVersionID, a.CurrentVersion = v.ID, v.Number
	if err := tx.UpdateArtifact(ctx, a); err != nil {
		return nil, err
	}
	view := s.view(ctx, p, a, nil)
	return &PublishResult{Artifact: view, Version: *v, Created: true, URL: view.URL, Mode: ModeNew}, nil
}

func (s *Artifacts) update(ctx context.Context, tx store.Store, p access.Principal, a *domain.Artifact, in PublishInput, title, kind string, manifest domain.Manifest, dataConfig json.RawMessage) (*PublishResult, error) {
	a, err := tx.GetArtifact(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	if in.ExpectedVersion > 0 && in.ExpectedVersion != a.CurrentVersion {
		return nil, domain.NewError(domain.ErrConflict, fmt.Sprintf("the artifact is now at version %d, not %d; fetch it again before publishing", a.CurrentVersion, in.ExpectedVersion))
	}
	now := time.Now()
	mode := in.Mode
	var v *domain.Version
	if mode == ModeOverwrite && a.CurrentVersionID != "" {
		if v, err = tx.GetVersion(ctx, a.CurrentVersionID); err != nil {
			return nil, err
		}
		rev := &domain.Revision{ID: newID(), VersionID: v.ID, Kind: v.Kind, Manifest: v.Manifest, DataConfig: v.DataConfig, ReplacedBy: p.UserID(), ReplacedAt: now}
		if err := tx.CreateRevision(ctx, rev); err != nil {
			return nil, err
		}
		v.Kind, v.Manifest, v.DataConfig, v.UpdatedAt = kind, manifest, dataConfig, now
		if in.Message != "" {
			v.Message = in.Message
		}
		if err := tx.UpdateVersionContent(ctx, v); err != nil {
			return nil, err
		}
	} else {
		mode = ModeNew
		max, err := tx.MaxVersionNumber(ctx, a.ID)
		if err != nil {
			return nil, err
		}
		v = &domain.Version{ID: newID(), ArtifactID: a.ID, Number: max + 1, Kind: kind, Manifest: manifest, DataConfig: dataConfig, Message: in.Message, CreatedBy: p.UserID(), CreatedAt: now, UpdatedAt: now}
		if err := tx.CreateVersion(ctx, v); err != nil {
			return nil, err
		}
	}
	a.Title, a.Kind, a.CurrentVersionID, a.CurrentVersion, a.UpdatedAt = title, kind, v.ID, v.Number, now
	if err := tx.UpdateArtifact(ctx, a); err != nil {
		return nil, err
	}
	view := s.view(ctx, p, a, nil)
	return &PublishResult{Artifact: view, Version: *v, URL: view.URL, Mode: mode}, nil
}

// passwordFor returns the hash that checks a visitor's password and the sealed copy admins can read back.
func (s *Artifacts) passwordFor(level domain.AccessLevel, password, currentHash, currentSealed string) (hash, sealed string, err error) {
	if level != domain.AccessPublicPassword {
		return "", "", nil
	}
	if password == "" {
		if currentHash != "" {
			return currentHash, currentSealed, nil
		}
		return "", "", domain.NewError(domain.ErrInvalid, "set a password for public, password-protected access")
	}
	if len(password) < 6 {
		return "", "", domain.NewError(domain.ErrInvalid, "passwords must be at least 6 characters")
	}
	if hash, err = auth.HashPassword(password); err != nil {
		return "", "", err
	}
	if s.sealer != nil {
		if sealed, err = s.sealer.Seal(password); err != nil {
			return "", "", err
		}
	}
	return hash, sealed, nil
}

// RevealPassword returns the password of a public, password-protected artifact to a signed-in
// member. Signing in already opens the artifact, so the password only matters for sharing it outside.
func (s *Artifacts) RevealPassword(ctx context.Context, p access.Principal, ref string) (string, error) {
	if !p.Authenticated() {
		return "", domain.ErrUnauthorized
	}
	a, err := s.Find(ctx, ref)
	if err != nil {
		return "", err
	}
	if !s.policy.Can(p, access.View, a) {
		return "", notVisible(p)
	}
	if a.Access != domain.AccessPublicPassword {
		return "", domain.NewError(domain.ErrInvalid, "this artifact is not password protected")
	}
	if a.PasswordSealed == "" || s.sealer == nil {
		return "", domain.NewError(domain.ErrInvalid, "this password was set before passwords could be shown; set a new one to see it here")
	}
	password, err := s.sealer.Open(a.PasswordSealed)
	if err != nil {
		return "", domain.NewError(domain.ErrInvalid, "this password can't be decrypted, probably because the instance secret changed; set a new one")
	}
	s.audit.Record(ctx, p.User, "artifact.password_reveal", "artifact", a.ID, map[string]string{"slug": a.Slug})
	return password, nil
}

func defaultTitle(files []artifact.File) string {
	if len(files) == 1 {
		name := files[0].Path
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[i+1:]
		}
		if i := strings.LastIndex(name, "."); i > 0 {
			name = name[:i]
		}
		return name
	}
	return "Untitled"
}

type ArtifactPatch struct {
	Title       *string             `json:"title,omitempty"`
	Description *string             `json:"description,omitempty"`
	Tags        *[]string           `json:"tags,omitempty"`
	Slug        *string             `json:"slug,omitempty"`
	Access      *domain.AccessLevel `json:"access,omitempty"`
	Password    *string             `json:"password,omitempty"`
	OwnerID     *string             `json:"ownerId,omitempty"`
}

func (s *Artifacts) Update(ctx context.Context, p access.Principal, ref string, patch ArtifactPatch) (*ArtifactView, error) {
	a, err := s.Find(ctx, ref)
	if err != nil {
		return nil, err
	}
	if !s.policy.Can(p, access.Manage, a) {
		return nil, domain.NewError(domain.ErrForbidden, "only the owner or an administrator can change this artifact's settings")
	}
	err = s.store.WithTx(ctx, func(tx store.Store) error {
		cur, err := s.reloadForManage(ctx, tx, p, a.ID)
		if err != nil {
			return err
		}
		a = cur
		if patch.Title != nil {
			if t := strings.TrimSpace(*patch.Title); t != "" {
				a.Title = t
			}
		}
		if patch.Description != nil {
			d, err := normalizeDescription(*patch.Description)
			if err != nil {
				return err
			}
			a.Description = d
		}
		if patch.Tags != nil {
			tags, err := resolveTags(ctx, tx, *patch.Tags)
			if err != nil {
				return err
			}
			if err := tx.SetArtifactTags(ctx, a.ID, tags); err != nil {
				return err
			}
			a.Tags = tags
		}
		if patch.Slug != nil && *patch.Slug != a.Slug {
			if err := ValidateSlug(*patch.Slug); err != nil {
				return err
			}
			if taken, err := tx.SlugTaken(ctx, *patch.Slug); err != nil {
				return err
			} else if taken {
				return domain.NewError(domain.ErrConflict, fmt.Sprintf("the link name %q is already used", *patch.Slug))
			}
			a.Slug = *patch.Slug
		}
		level := a.Access
		if patch.Access != nil {
			if !patch.Access.Valid() {
				return domain.NewError(domain.ErrInvalid, "access must be private, internal_view, internal_write, public_password or public")
			}
			level = *patch.Access
		}
		password := ""
		if patch.Password != nil {
			password = *patch.Password
		}
		hash, sealed, err := s.passwordFor(level, password, a.PasswordHash, a.PasswordSealed)
		if err != nil {
			return err
		}
		a.Access, a.PasswordHash, a.PasswordSealed = level, hash, sealed
		if patch.OwnerID != nil && *patch.OwnerID != a.OwnerID {
			if !p.User.IsAdmin() {
				return domain.NewError(domain.ErrForbidden, "only administrators can transfer ownership")
			}
			owner, err := tx.GetUser(ctx, *patch.OwnerID)
			if err != nil {
				return err
			}
			a.OwnerID = owner.ID
		}
		a.UpdatedAt = time.Now()
		return tx.UpdateArtifact(ctx, a)
	})
	if err != nil {
		return nil, err
	}
	detail := map[string]any{}
	if patch.Access != nil {
		detail["access"] = *patch.Access
	}
	if patch.Slug != nil {
		detail["slug"] = *patch.Slug
	}
	if patch.Password != nil {
		detail["passwordChanged"] = true
	}
	if patch.OwnerID != nil {
		detail["ownerId"] = *patch.OwnerID
	}
	if patch.Tags != nil {
		detail["tags"] = a.Tags
	}
	s.audit.Record(ctx, p.User, "artifact.update", "artifact", a.ID, detail)
	return s.view(ctx, p, a, nil), nil
}

type VersionView struct {
	domain.Version
	Author    *Person           `json:"author,omitempty"`
	Revisions []domain.Revision `json:"revisions,omitempty"`
	URL       string            `json:"url"`
}

func (s *Artifacts) Versions(ctx context.Context, p access.Principal, ref string) ([]VersionView, error) {
	a, err := s.Find(ctx, ref)
	if err != nil {
		return nil, err
	}
	if !s.policy.Can(p, access.View, a) {
		return nil, notVisible(p)
	}
	versions, err := s.store.ListVersions(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	canWrite := s.policy.Can(p, access.Write, a)
	people := map[string]*Person{}
	out := make([]VersionView, 0, len(versions))
	for _, v := range versions {
		vv := VersionView{Version: v, URL: fmt.Sprintf("%s/v%d/", s.contentURL(a.Slug), v.Number)}
		if person, ok := people[v.CreatedBy]; ok {
			vv.Author = person
		} else if u, err := s.store.GetUser(ctx, v.CreatedBy); err == nil {
			vv.Author = personOf(u)
			people[v.CreatedBy] = vv.Author
		}
		if canWrite {
			if vv.Revisions, err = s.store.ListRevisions(ctx, v.ID); err != nil {
				return nil, err
			}
		}
		out = append(out, vv)
	}
	return out, nil
}

// Restore publishes a copy of an earlier version as the newest version.
func (s *Artifacts) Restore(ctx context.Context, p access.Principal, ref string, number int) (*PublishResult, error) {
	a, err := s.Find(ctx, ref)
	if err != nil {
		return nil, err
	}
	if !s.policy.Can(p, access.Write, a) {
		return nil, domain.ErrForbidden
	}
	old, err := s.store.GetVersionByNumber(ctx, a.ID, number)
	if err != nil {
		return nil, err
	}
	return s.republish(ctx, p, a, old.Kind, old.Manifest, old.DataConfig, fmt.Sprintf("Restored from version %d", number), ModeNew)
}

// RestoreRevision puts back what a version held before it was overwritten.
func (s *Artifacts) RestoreRevision(ctx context.Context, p access.Principal, ref, revisionID string) (*PublishResult, error) {
	a, err := s.Find(ctx, ref)
	if err != nil {
		return nil, err
	}
	if !s.policy.Can(p, access.Write, a) {
		return nil, domain.ErrForbidden
	}
	rev, err := s.store.GetRevision(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	if rev.VersionID != a.CurrentVersionID {
		return nil, domain.NewError(domain.ErrInvalid, "only revisions of the current version can be restored")
	}
	return s.republish(ctx, p, a, rev.Kind, rev.Manifest, rev.DataConfig, "Undid an overwrite", ModeOverwrite)
}

func (s *Artifacts) republish(ctx context.Context, p access.Principal, a *domain.Artifact, kind string, manifest domain.Manifest, dataConfig json.RawMessage, message string, mode PublishMode) (*PublishResult, error) {
	var result *PublishResult
	err := s.store.WithTx(ctx, func(tx store.Store) error {
		var err error
		result, err = s.update(ctx, tx, p, a, PublishInput{Mode: mode, Message: message}, a.Title, kind, manifest, dataConfig)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.audit.Record(ctx, p.User, "artifact.restore", "artifact", a.ID, map[string]any{"version": result.Version.Number, "mode": mode})
	return result, nil
}

func (s *Artifacts) Archive(ctx context.Context, p access.Principal, ref string) error {
	return s.setDeleted(ctx, p, ref, true)
}

func (s *Artifacts) Unarchive(ctx context.Context, p access.Principal, ref string) error {
	return s.setDeleted(ctx, p, ref, false)
}

func (s *Artifacts) setDeleted(ctx context.Context, p access.Principal, ref string, deleted bool) error {
	a, err := s.Find(ctx, ref)
	if err != nil {
		return err
	}
	if !s.policy.Can(p, access.Manage, a) {
		return domain.ErrForbidden
	}
	err = s.store.WithTx(ctx, func(tx store.Store) error {
		cur, err := s.reloadForManage(ctx, tx, p, a.ID)
		if err != nil {
			return err
		}
		a = cur
		if deleted {
			now := time.Now()
			a.DeletedAt = &now
		} else {
			a.DeletedAt = nil
		}
		return tx.UpdateArtifact(ctx, a)
	})
	if err != nil {
		return err
	}
	action := "artifact.unarchive"
	if deleted {
		action = "artifact.archive"
	}
	s.audit.Record(ctx, p.User, action, "artifact", a.ID, map[string]string{"slug": a.Slug})
	return nil
}

// reloadForManage re-reads the artifact inside tx so a settings change writes
// over the current row, not a copy read before a concurrent publish.
func (s *Artifacts) reloadForManage(ctx context.Context, tx store.Store, p access.Principal, id string) (*domain.Artifact, error) {
	a, err := tx.GetArtifact(ctx, id)
	if err != nil {
		return nil, err
	}
	if !s.policy.Can(p, access.Manage, a) {
		return nil, domain.ErrForbidden
	}
	return a, nil
}
