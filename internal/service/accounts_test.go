package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/profoundpanda/postview/internal/auth"
	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/settings"
	"github.com/profoundpanda/postview/internal/store/sqlite"
)

func newAccounts(t *testing.T) (*Accounts, *settings.Service) {
	t.Helper()
	st, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	set := settings.NewService(st, settings.Secrets{})
	return NewAccounts(st, set, NewAuditor(st)), set
}

func ident(email string) auth.Identity {
	return auth.Identity{Provider: "google", Subject: "sub-" + email, Email: email, EmailVerified: true, Name: email}
}

func TestAdmission(t *testing.T) {
	ctx := context.Background()
	acc, set := newAccounts(t)

	if _, err := acc.SignIn(ctx, ident("first@acme.com"), ""); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("sign-in before setup must fail, got %v", err)
	}
	token, err := acc.IssueSetupToken(ctx)
	if err != nil || token == "" {
		t.Fatalf("token: %q %v", token, err)
	}
	if _, err := acc.SignIn(ctx, ident("first@acme.com"), "wrong"); err == nil {
		t.Fatal("wrong setup token must fail")
	}
	admin, err := acc.SignIn(ctx, ident("first@acme.com"), token)
	if err != nil || !admin.IsAdmin() {
		t.Fatalf("first sign-in should create admin: %+v %v", admin, err)
	}
	if _, err := acc.SignIn(ctx, ident("second@acme.com"), token); err == nil {
		t.Fatal("setup token must not be reusable")
	}

	if _, err := acc.SignIn(ctx, ident("stranger@acme.com"), ""); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("uninvited sign-in must fail, got %v", err)
	}
	set.Update(ctx, func(s *settings.Settings) error { s.AllowedDomains = []string{"acme.com"}; return nil })
	if u, err := acc.SignIn(ctx, ident("stranger@acme.com"), ""); err != nil || u.Role != domain.RoleMember {
		t.Fatalf("allowed domain should admit member: %v", err)
	}

	if _, err := acc.Invite(ctx, admin, "Guest@Other.org", domain.RoleMember); err != nil {
		t.Fatal(err)
	}
	if _, err := acc.SignIn(ctx, ident("guest@other.org"), ""); err != nil {
		t.Fatalf("invited sign-in should work: %v", err)
	}

	unverified := ident("x@acme.com")
	unverified.EmailVerified = false
	if _, err := acc.SignIn(ctx, unverified, ""); err == nil {
		t.Fatal("unverified email must fail")
	}
}

func TestLastAdminProtected(t *testing.T) {
	ctx := context.Background()
	acc, _ := newAccounts(t)
	token, _ := acc.IssueSetupToken(ctx)
	admin, _ := acc.SignIn(ctx, ident("a@acme.com"), token)
	member := domain.RoleMember
	if _, err := acc.UpdateUser(ctx, admin, admin.ID, UserPatch{Role: &member}); err == nil {
		t.Fatal("demoting the last admin must fail")
	}
}

func TestAdminsGetAnEmptyInviteList(t *testing.T) {
	ctx := context.Background()
	acc, _ := newAccounts(t)
	token, _ := acc.IssueSetupToken(ctx)
	admin, _ := acc.SignIn(ctx, ident("a@acme.com"), token)
	people, err := acc.ListPeople(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	if people.Invites == nil {
		t.Fatal("invites must be [] rather than null, which breaks the People tab")
	}
}
