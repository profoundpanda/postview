package service

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/profoundpanda/postview/internal/auth"
	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/settings"
	"github.com/profoundpanda/postview/internal/store"
)

const setupTokenKey = "setup_token_hash"

type Accounts struct {
	store    store.Store
	settings *settings.Service
	audit    *Auditor
}

func NewAccounts(st store.Store, s *settings.Service, a *Auditor) *Accounts {
	return &Accounts{store: st, settings: s, audit: a}
}

// SetupNeeded reports whether nobody has signed in yet.
func (s *Accounts) SetupNeeded(ctx context.Context) (bool, error) {
	n, err := s.store.CountUsers(ctx)
	return n == 0, err
}

// IssueSetupToken creates a fresh one-time token that lets the first person to
// sign in claim the instance. It returns "" once setup is complete.
func (s *Accounts) IssueSetupToken(ctx context.Context) (string, error) {
	needed, err := s.SetupNeeded(ctx)
	if err != nil || !needed {
		return "", err
	}
	token := auth.RandomToken("setup_")
	return token, s.store.SetSetting(ctx, setupTokenKey, auth.HashToken(token))
}

func (s *Accounts) VerifySetupToken(ctx context.Context, token string) error {
	return verifySetupToken(ctx, s.store, token)
}

func verifySetupToken(ctx context.Context, st store.Store, token string) error {
	n, err := st.CountUsers(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		return domain.NewError(domain.ErrConflict, "setup is already complete")
	}
	stored, ok, err := st.GetSetting(ctx, setupTokenKey)
	if err != nil {
		return err
	}
	if !ok || token == "" || stored != auth.HashToken(token) {
		return domain.NewError(domain.ErrForbidden, "the setup link is invalid; restart the server to print a new one")
	}
	return nil
}

// SignIn resolves a provider identity to a user, admitting new people by setup
// token, invite or allowed email domain.
func (s *Accounts) SignIn(ctx context.Context, id auth.Identity, setupToken string) (*domain.User, error) {
	if !id.EmailVerified || id.Email == "" {
		return nil, domain.NewError(domain.ErrForbidden, "your account's email address is not verified")
	}
	id.Email = strings.ToLower(id.Email)
	cfg, err := s.settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	if !cfg.EmailPermitted(id.Email) {
		return nil, domain.NewError(domain.ErrForbidden, "only "+domainList(cfg.AllowedDomains)+" accounts can sign in to this instance")
	}
	var user *domain.User
	err = s.store.WithTx(ctx, func(tx store.Store) error {
		var err error
		user, err = s.resolve(ctx, tx, id, setupToken)
		return err
	})
	if err != nil {
		return nil, err
	}
	if !user.Active() {
		return nil, domain.NewError(domain.ErrForbidden, "your account has been disabled by an administrator")
	}
	s.audit.Record(ctx, user, "user.sign_in", "user", user.ID, map[string]string{"provider": id.Provider})
	return user, nil
}

func (s *Accounts) resolve(ctx context.Context, tx store.Store, id auth.Identity, setupToken string) (*domain.User, error) {
	if link, err := tx.GetIdentity(ctx, id.Provider, id.Subject); err == nil {
		u, err := tx.GetUser(ctx, link.UserID)
		if err != nil {
			return nil, err
		}
		return u, refreshProfile(ctx, tx, u, id)
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	if u, err := tx.GetUserByEmail(ctx, id.Email); err == nil {
		if err := tx.CreateIdentity(ctx, domain.Identity{Provider: id.Provider, Subject: id.Subject, UserID: u.ID}); err != nil {
			return nil, err
		}
		return u, refreshProfile(ctx, tx, u, id)
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	role, err := s.admission(ctx, tx, id.Email, setupToken)
	if err != nil {
		return nil, err
	}
	u := &domain.User{ID: newID(), Email: id.Email, Name: id.Name, AvatarURL: id.AvatarURL, Role: role, CreatedAt: time.Now()}
	if err := tx.CreateUser(ctx, u); err != nil {
		return nil, err
	}
	if err := tx.CreateIdentity(ctx, domain.Identity{Provider: id.Provider, Subject: id.Subject, UserID: u.ID}); err != nil {
		return nil, err
	}
	if err := tx.DeleteInvite(ctx, id.Email); err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Accounts) admission(ctx context.Context, tx store.Store, email, setupToken string) (domain.Role, error) {
	if setupToken != "" {
		if err := verifySetupToken(ctx, tx, setupToken); err != nil {
			return "", err
		}
		return domain.RoleAdmin, tx.SetSetting(ctx, setupTokenKey, "")
	}
	if n, err := tx.CountUsers(ctx); err != nil {
		return "", err
	} else if n == 0 {
		return "", domain.NewError(domain.ErrForbidden, "this instance hasn't been set up yet; use the setup link from the server logs")
	}
	if inv, err := tx.GetInvite(ctx, email); err == nil {
		return inv.Role, nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return "", err
	}
	cfg, err := s.settings.Get(ctx)
	if err != nil {
		return "", err
	}
	if cfg.DomainAllowed(email) {
		return domain.RoleMember, nil
	}
	return "", domain.NewError(domain.ErrForbidden, email+" hasn't been invited; ask an administrator for an invite")
}

func domainList(domains []string) string {
	out := make([]string, len(domains))
	for i, d := range domains {
		out[i] = "@" + d
	}
	return strings.Join(out, " or ")
}

func refreshProfile(ctx context.Context, tx store.Store, u *domain.User, id auth.Identity) error {
	if id.Name == "" || (u.Name == id.Name && u.AvatarURL == id.AvatarURL) {
		return nil
	}
	u.Name, u.AvatarURL = id.Name, id.AvatarURL
	return tx.UpdateUser(ctx, u)
}

type People struct {
	Users   []domain.User   `json:"users"`
	Invites []domain.Invite `json:"invites"`
}

func (s *Accounts) ListPeople(ctx context.Context, actor *domain.User) (*People, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized
	}
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := &People{Users: users, Invites: []domain.Invite{}}
	if actor.IsAdmin() {
		invites, err := s.store.ListInvites(ctx)
		if err != nil {
			return nil, err
		}
		if invites != nil {
			out.Invites = invites
		}
	}
	return out, nil
}

func (s *Accounts) Invite(ctx context.Context, actor *domain.User, email string, role domain.Role) (*domain.Invite, error) {
	if !actor.IsAdmin() {
		return nil, domain.ErrForbidden
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(email))
	if err != nil {
		return nil, domain.NewError(domain.ErrInvalid, "enter a valid email address")
	}
	if role == "" {
		role = domain.RoleMember
	}
	if !role.Valid() {
		return nil, domain.NewError(domain.ErrInvalid, "role must be admin or member")
	}
	email = strings.ToLower(addr.Address)
	cfg, err := s.settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	if !cfg.EmailPermitted(email) {
		return nil, domain.NewError(domain.ErrInvalid, "only "+domainList(cfg.AllowedDomains)+" addresses can sign in to this instance")
	}
	if _, err := s.store.GetUserByEmail(ctx, email); err == nil {
		return nil, domain.NewError(domain.ErrConflict, email+" already has an account")
	}
	inv := domain.Invite{Email: email, Role: role, InvitedBy: actor.ID, CreatedAt: time.Now()}
	if err := s.store.UpsertInvite(ctx, inv); err != nil {
		return nil, err
	}
	s.audit.Record(ctx, actor, "invite.create", "invite", email, map[string]string{"role": string(role)})
	return &inv, nil
}

func (s *Accounts) RevokeInvite(ctx context.Context, actor *domain.User, email string) error {
	if !actor.IsAdmin() {
		return domain.ErrForbidden
	}
	if err := s.store.DeleteInvite(ctx, strings.ToLower(email)); err != nil {
		return err
	}
	s.audit.Record(ctx, actor, "invite.revoke", "invite", email, nil)
	return nil
}

type UserPatch struct {
	Role     *domain.Role `json:"role,omitempty"`
	Disabled *bool        `json:"disabled,omitempty"`
}

func (s *Accounts) UpdateUser(ctx context.Context, actor *domain.User, id string, patch UserPatch) (*domain.User, error) {
	if !actor.IsAdmin() {
		return nil, domain.ErrForbidden
	}
	var updated *domain.User
	err := s.store.WithTx(ctx, func(tx store.Store) error {
		u, err := tx.GetUser(ctx, id)
		if err != nil {
			return err
		}
		wasActiveAdmin := u.IsAdmin() && u.Active()
		if patch.Role != nil {
			if !patch.Role.Valid() {
				return domain.NewError(domain.ErrInvalid, "role must be admin or member")
			}
			u.Role = *patch.Role
		}
		if patch.Disabled != nil {
			if *patch.Disabled && u.ID == actor.ID {
				return domain.NewError(domain.ErrInvalid, "you can't disable your own account")
			}
			if *patch.Disabled && u.DisabledAt == nil {
				now := time.Now()
				u.DisabledAt = &now
			} else if !*patch.Disabled {
				u.DisabledAt = nil
			}
		}
		if wasActiveAdmin && !(u.IsAdmin() && u.Active()) {
			if err := ensureAnotherAdmin(ctx, tx, u.ID); err != nil {
				return err
			}
		}
		if err := tx.UpdateUser(ctx, u); err != nil {
			return err
		}
		if !u.Active() {
			if err := tx.DeleteUserSessions(ctx, u.ID); err != nil {
				return err
			}
		}
		updated = u
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.audit.Record(ctx, actor, "user.update", "user", id, patch)
	return updated, nil
}

func ensureAnotherAdmin(ctx context.Context, tx store.Store, exceptID string) error {
	users, err := tx.ListUsers(ctx)
	if err != nil {
		return err
	}
	for _, u := range users {
		if u.ID != exceptID && u.IsAdmin() && u.Active() {
			return nil
		}
	}
	return domain.NewError(domain.ErrInvalid, "there must always be at least one active administrator")
}
