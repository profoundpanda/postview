package access

import (
	"strings"
	"testing"
	"time"

	"github.com/profoundpanda/postview/internal/domain"
)

func TestMatrix(t *testing.T) {
	owner := &domain.User{ID: "owner", Role: domain.RoleMember}
	member := &domain.User{ID: "member", Role: domain.RoleMember}
	admin := &domain.User{ID: "admin", Role: domain.RoleAdmin}
	now := time.Now()
	disabled := &domain.User{ID: "gone", Role: domain.RoleMember, DisabledAt: &now}

	principals := map[string]Principal{
		"anonymous": Anonymous(),
		"unlocked":  {Unlocked: map[string]bool{"a": true}},
		"member":    For(member),
		"owner":     For(owner),
		"admin":     For(admin),
		"disabled":  For(disabled),
	}

	// expected[level][principal] = "vwm" flags for view/write/manage.
	expected := map[domain.AccessLevel]map[string]string{
		domain.AccessPrivate:        {"anonymous": "", "unlocked": "", "member": "", "owner": "vwm", "admin": "vwm", "disabled": ""},
		domain.AccessPublic:         {"anonymous": "v", "unlocked": "v", "member": "v", "owner": "vwm", "admin": "vwm", "disabled": "v"},
		domain.AccessPublicPassword: {"anonymous": "", "unlocked": "v", "member": "v", "owner": "vwm", "admin": "vwm", "disabled": ""},
		domain.AccessInternalView:   {"anonymous": "", "unlocked": "", "member": "v", "owner": "vwm", "admin": "vwm", "disabled": ""},
		domain.AccessInternalWrite:  {"anonymous": "", "unlocked": "", "member": "vw", "owner": "vwm", "admin": "vwm", "disabled": ""},
	}

	policy := DefaultPolicy()
	for level, row := range expected {
		art := &domain.Artifact{ID: "a", OwnerID: "owner", Access: level}
		for name, flags := range row {
			p := principals[name]
			for i, action := range []Action{View, Write, Manage} {
				want := strings.IndexByte(flags, "vwm"[i]) >= 0
				if got := policy.Can(p, action, art); got != want {
					t.Errorf("%s / %s / %s: got %v want %v", level, name, action, got, want)
				}
			}
		}
	}
}

func TestDeletedArtifactsOnlyManageable(t *testing.T) {
	now := time.Now()
	art := &domain.Artifact{ID: "a", OwnerID: "owner", Access: domain.AccessPublic, DeletedAt: &now}
	owner := For(&domain.User{ID: "owner", Role: domain.RoleMember})
	p := DefaultPolicy()
	if p.Can(Anonymous(), View, art) || p.Can(owner, View, art) {
		t.Fatal("deleted artifacts must not be viewable")
	}
	if !p.Can(owner, Manage, art) {
		t.Fatal("owner should be able to restore")
	}
}

func TestGrants(t *testing.T) {
	now := time.Now()
	viewer := &domain.User{ID: "viewer", Role: domain.RoleMember}
	editor := &domain.User{ID: "editor", Role: domain.RoleMember, GroupIDs: []string{"eng"}}
	outsider := &domain.User{ID: "outsider", Role: domain.RoleMember, GroupIDs: []string{"sales"}}
	gone := &domain.User{ID: "gone", Role: domain.RoleMember, GroupIDs: []string{"eng"}, DisabledAt: &now}
	art := &domain.Artifact{ID: "a", OwnerID: "owner", Access: domain.AccessPrivate, Grants: []domain.Grant{
		{Type: domain.SubjectUser, ID: "viewer", Role: domain.GrantView},
		{Type: domain.SubjectGroup, ID: "eng", Role: domain.GrantWrite},
	}}
	policy := DefaultPolicy()
	for _, c := range []struct {
		name  string
		p     Principal
		flags string
	}{
		{"person with a view grant", For(viewer), "v"},
		{"member of a group with a write grant", For(editor), "vw"},
		{"member of another group", For(outsider), ""},
		{"disabled member of the group", For(gone), ""},
		{"anonymous", Anonymous(), ""},
	} {
		got := ""
		for i, action := range []Action{View, Write, Manage} {
			if policy.Can(c.p, action, art) {
				got += string("vwm"[i])
			}
		}
		if got != c.flags {
			t.Errorf("%s: got %q, want %q", c.name, got, c.flags)
		}
	}

	art.DeletedAt = &now
	if policy.Can(For(editor), View, art) {
		t.Error("grants must not open archived artifacts")
	}
}
