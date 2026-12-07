package service

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/profoundpanda/postview/internal/artifact"
	"github.com/profoundpanda/postview/internal/domain"
)

func TestTagsAndSearch(t *testing.T) {
	f := newFixture(t)
	tags := NewTags(f.svc.store, f.svc.audit)
	admin := &domain.User{ID: "admin", Role: domain.RoleAdmin}

	if _, err := tags.Create(f.ctx, nil, "gtm"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("creating a tag needs a signed-in user, got %v", err)
	}
	for _, n := range []string{"GTM", "engineering", "customer"} {
		if _, err := tags.Create(f.ctx, f.member.User, n); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tags.Create(f.ctx, admin, "gtm"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate tag should conflict, got %v", err)
	}
	if _, err := tags.Create(f.ctx, admin, "Go To Market"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("tag with spaces should be invalid, got %v", err)
	}

	_, err := f.svc.Publish(f.ctx, f.owner, PublishInput{Title: "Pipeline", Tags: []string{"sales"}, Files: []artifact.File{f.upload(t, "a.html", "<p>a</p>")}})
	if err == nil || !strings.Contains(err.Error(), "choose from: customer, engineering, gtm") {
		t.Fatalf("unknown tag should list the valid ones, got %v", err)
	}
	res, err := f.svc.Publish(f.ctx, f.owner, PublishInput{Access: domain.AccessInternalView, Title: "Pipeline", Description: "Q3  win rates\\nby segment", Tags: []string{"gtm", "#Customer", "gtm"}, Files: []artifact.File{f.upload(t, "a.html", "<p>a</p>")}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Artifact.Tags, []string{"customer", "gtm"}) {
		t.Fatalf("tags should be normalized and sorted, got %v", res.Artifact.Tags)
	}
	if _, err := f.svc.Publish(f.ctx, f.owner, PublishInput{Access: domain.AccessInternalView, Title: "Runbook", Files: []artifact.File{f.upload(t, "b.html", "<p>b</p>")}}); err != nil {
		t.Fatal(err)
	}

	got, _ := f.svc.Get(f.ctx, f.owner, "pipeline")
	if got.Description != `Q3 win rates\nby segment` || !slices.Equal(got.Tags, []string{"customer", "gtm"}) {
		t.Fatalf("stored details wrong: %q %v", got.Description, got.Tags)
	}

	titles := func(fl ListFilter) []string {
		list, err := f.svc.List(f.ctx, f.member, fl)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, a := range list {
			out = append(out, a.Title)
		}
		return out
	}
	if got := titles(ListFilter{Query: "win segment"}); !slices.Equal(got, []string{"Pipeline"}) {
		t.Fatalf("search by description words: %v", got)
	}
	if got := titles(ListFilter{Query: "o@x"}); len(got) != 2 {
		t.Fatalf("search by owner email: %v", got)
	}
	if got := titles(ListFilter{Tags: []string{"gtm", "customer"}}); !slices.Equal(got, []string{"Pipeline"}) {
		t.Fatalf("filter by tags: %v", got)
	}
	if got := titles(ListFilter{Query: "100%"}); len(got) != 0 {
		t.Fatalf("%% must match literally: %v", got)
	}

	if _, err := f.svc.Update(f.ctx, f.member, "pipeline", ArtifactPatch{Tags: &[]string{}}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("a viewer must not change tags, got %v", err)
	}
	if err := tags.Rename(f.ctx, f.member.User, "gtm", "sales"); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.svc.Get(f.ctx, f.owner, "pipeline"); !slices.Equal(got.Tags, []string{"customer", "sales"}) {
		t.Fatalf("rename should follow onto artifacts, got %v", got.Tags)
	}
	if err := tags.Delete(f.ctx, f.member.User, "customer"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("only admins may delete tags, got %v", err)
	}
	if err := tags.Delete(f.ctx, admin, "customer"); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.svc.Get(f.ctx, f.owner, "pipeline"); !slices.Equal(got.Tags, []string{"sales"}) {
		t.Fatalf("delete should remove the tag from artifacts, got %v", got.Tags)
	}
	list, _ := tags.List(f.ctx, f.member.User)
	if len(list) != 2 || list[1].Name != "sales" || list[1].Artifacts != 1 {
		t.Fatalf("tag counts: %+v", list)
	}
}
