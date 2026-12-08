package service

import (
	"errors"
	"testing"
	"time"

	"github.com/profoundpanda/postview/internal/access"
	"github.com/profoundpanda/postview/internal/artifact"
	"github.com/profoundpanda/postview/internal/domain"
)

func TestSharingWithGroupsAndPeople(t *testing.T) {
	f := newFixture(t)
	admin := &domain.User{ID: "admin", Email: "a@x.com", Role: domain.RoleAdmin, CreatedAt: time.Now()}
	other := &domain.User{ID: "other", Email: "other@x.com", Role: domain.RoleMember, CreatedAt: time.Now()}
	for _, u := range []*domain.User{admin, other} {
		if err := f.st.CreateUser(f.ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	groups := NewGroups(f.st, NewAuditor(f.st))
	as := func(id string) access.Principal {
		t.Helper()
		u, err := f.st.GetUser(f.ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return access.For(u)
	}

	if _, err := groups.Create(f.ctx, f.member.User, GroupInput{Name: "Finance"}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("members must not create groups, got %v", err)
	}
	finance, err := groups.Create(f.ctx, admin, GroupInput{Name: "  Finance  ", Description: "Month end"})
	if err != nil {
		t.Fatal(err)
	}
	if finance.Name != "Finance" {
		t.Fatalf("name = %q", finance.Name)
	}
	if _, err := groups.Create(f.ctx, admin, GroupInput{Name: "finance"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("names must be unique ignoring case, got %v", err)
	}
	if _, err := groups.SetMembers(f.ctx, admin, finance.ID, []string{"member", "nobody"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("unknown members must be refused, got %v", err)
	}
	if _, err := groups.SetMembers(f.ctx, admin, finance.ID, []string{"member", "member"}); err != nil {
		t.Fatal(err)
	}
	if list, _ := groups.List(f.ctx, other); len(list) != 1 || len(list[0].MemberIDs) != 1 {
		t.Fatalf("every member lists groups with their members: %+v", list)
	}

	res, err := f.svc.Publish(f.ctx, f.owner, PublishInput{Title: "Close", Access: domain.AccessPrivate, Files: []artifact.File{f.upload(t, "index.html", "<h1>close</h1>")}})
	if err != nil {
		t.Fatal(err)
	}
	id := res.Artifact.ID
	if _, err := f.svc.Share(f.ctx, as("member"), id, []ShareChange{{Group: "Finance", Role: "view"}}); err == nil {
		t.Fatal("a member who can't manage must not share")
	}
	if _, err := f.svc.Share(f.ctx, f.owner, id, []ShareChange{{Group: "Marketing", Role: "view"}}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("unknown group must be refused, got %v", err)
	}
	v, err := f.svc.Share(f.ctx, f.owner, id, []ShareChange{{Group: "finance", Role: "view"}, {Email: "O@x.com", Role: "write"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.SharedWith) != 1 || v.SharedWith[0].Name != "Finance" {
		t.Fatalf("sharedWith = %+v, want only Finance (the owner's own grant is dropped)", v.SharedWith)
	}

	if _, err := f.svc.Get(f.ctx, as("member"), id); err != nil {
		t.Fatalf("a group member should open the shared artifact: %v", err)
	}
	if got, _ := f.svc.Get(f.ctx, as("member"), id); got.SharedWith != nil || got.Permissions.CanWrite {
		t.Fatalf("a viewer sees no sharing details and can't write: %+v", got)
	}
	if _, err := f.svc.Get(f.ctx, as("other"), id); err == nil {
		t.Fatal("someone outside the group must not open it")
	}
	if list, _ := f.svc.List(f.ctx, as("member"), ListFilter{}); len(list) != 1 {
		t.Fatalf("the shared artifact is listed for the group member, got %d", len(list))
	}
	if _, err := f.svc.Publish(f.ctx, as("member"), PublishInput{Artifact: id, Files: []artifact.File{f.upload(t, "index.html", "<h1>v2</h1>")}}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("a view share must not allow publishing, got %v", err)
	}

	if _, err := f.svc.Share(f.ctx, f.owner, id, []ShareChange{{Email: "other@x.com", Role: "write"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Publish(f.ctx, as("other"), PublishInput{Artifact: id, Files: []artifact.File{f.upload(t, "index.html", "<h1>v2</h1>")}}); err != nil {
		t.Fatalf("a write share allows publishing: %v", err)
	}
	if _, err := f.svc.Update(f.ctx, as("other"), id, ArtifactPatch{Access: ptrTo(domain.AccessPublic)}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("a write share must not allow changing access, got %v", err)
	}

	if _, err := groups.SetMembers(f.ctx, admin, finance.ID, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Get(f.ctx, as("member"), id); err == nil {
		t.Fatal("leaving the group must remove access")
	}
	if _, err := groups.SetMembers(f.ctx, admin, finance.ID, []string{"member"}); err != nil {
		t.Fatal(err)
	}
	if err := groups.Delete(f.ctx, admin, finance.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Get(f.ctx, as("member"), id); err == nil {
		t.Fatal("deleting the group must remove access")
	}
	v, err = f.svc.Share(f.ctx, f.owner, id, []ShareChange{{Email: "other@x.com", Role: "none"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.SharedWith) != 0 {
		t.Fatalf("all shares should be gone: %+v", v.SharedWith)
	}
	if _, err := f.svc.Get(f.ctx, as("other"), id); err == nil {
		t.Fatal("removing the share must remove access")
	}
}

func ptrTo[T any](v T) *T { return &v }
