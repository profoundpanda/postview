package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/profoundpanda/postview/internal/access"
	"github.com/profoundpanda/postview/internal/artifact"
	"github.com/profoundpanda/postview/internal/auth"
	blobfs "github.com/profoundpanda/postview/internal/blob/fs"
	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/settings"
	"github.com/profoundpanda/postview/internal/store/sqlite"
)

type fixture struct {
	svc           *Artifacts
	st            *sqlite.Store
	owner, member access.Principal
	ctx           context.Context
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	st, err := sqlite.Open(ctx, filepath.Join(dir, "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	blobs, _ := blobfs.New(filepath.Join(dir, "blobs"))
	owner := &domain.User{ID: "owner", Email: "o@x.com", Role: domain.RoleMember, CreatedAt: time.Now()}
	member := &domain.User{ID: "member", Email: "m@x.com", Role: domain.RoleMember, CreatedAt: time.Now()}
	st.CreateUser(ctx, owner)
	st.CreateUser(ctx, member)
	svc := NewArtifacts(ArtifactsDeps{
		Store: st, Blobs: blobs, Policy: access.DefaultPolicy(),
		Kinds:      artifact.NewRegistry(artifact.Site{}, artifact.HTML{}, artifact.Markdown{}),
		Settings:   settings.NewService(st, settings.Secrets{}),
		Audit:      NewAuditor(st),
		ContentURL: func(slug string) string { return "https://" + slug + ".content.test" },
		Sealer:     auth.NewSealer([]byte("test secret")),
	})
	return &fixture{svc: svc, st: st, owner: access.For(owner), member: access.For(member), ctx: ctx}
}

func (f *fixture) upload(t *testing.T, path, body string) artifact.File {
	t.Helper()
	sum := sha256.Sum256([]byte(body))
	hash := hex.EncodeToString(sum[:])
	if _, err := f.svc.Upload(f.ctx, f.owner, hash, strings.NewReader(body)); err != nil {
		t.Fatal(err)
	}
	return artifact.File{Path: path, Hash: hash, Size: int64(len(body))}
}

func TestPublishNewAndOverwrite(t *testing.T) {
	f := newFixture(t)
	res, err := f.svc.Publish(f.ctx, f.owner, PublishInput{Title: "Launch Plan", Files: []artifact.File{f.upload(t, "plan.html", "<h1>v1</h1>")}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Artifact.Slug != "launch-plan" || res.Version.Number != 1 || res.Artifact.Access != domain.AccessPrivate {
		t.Fatalf("unexpected create result: %+v", res.Artifact)
	}
	id := res.Artifact.ID

	res, err = f.svc.Publish(f.ctx, f.owner, PublishInput{Artifact: id, Mode: ModeOverwrite, Files: []artifact.File{f.upload(t, "plan.html", "<h1>v1b</h1>")}})
	if err != nil || res.Version.Number != 1 {
		t.Fatalf("overwrite should keep version 1: %v %v", res, err)
	}
	versions, _ := f.svc.Versions(f.ctx, f.owner, id)
	if len(versions) != 1 || len(versions[0].Revisions) != 1 {
		t.Fatalf("overwrite should leave one revision: %+v", versions)
	}

	res, err = f.svc.Publish(f.ctx, f.owner, PublishInput{Artifact: id, Files: []artifact.File{f.upload(t, "plan.html", "<h1>v2</h1>")}})
	if err != nil || res.Version.Number != 2 {
		t.Fatalf("new should create version 2: %v", err)
	}
	if _, err := f.svc.Publish(f.ctx, f.owner, PublishInput{Artifact: id, ExpectedVersion: 1, Files: []artifact.File{f.upload(t, "plan.html", "x")}}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale expected version must conflict, got %v", err)
	}

	res, err = f.svc.RestoreRevision(f.ctx, f.owner, id, versions[0].Revisions[0].ID)
	if err == nil {
		t.Fatal("revisions of old versions can't be restored")
	}
	res, err = f.svc.Restore(f.ctx, f.owner, id, 1)
	if err != nil || res.Version.Number != 3 {
		t.Fatalf("restore should publish version 3: %v", err)
	}
}

func TestPublishPermissions(t *testing.T) {
	f := newFixture(t)
	res, _ := f.svc.Publish(f.ctx, f.owner, PublishInput{Title: "Doc", Files: []artifact.File{f.upload(t, "a.md", "# hi")}})
	id := res.Artifact.ID
	if _, err := f.svc.Publish(f.ctx, f.member, PublishInput{Artifact: id, Files: []artifact.File{f.upload(t, "a.md", "# changed")}}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("member must not publish to internal_view, got %v", err)
	}
	level := domain.AccessInternalWrite
	if _, err := f.svc.Update(f.ctx, f.member, id, ArtifactPatch{Access: &level}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatal("member must not change access")
	}
	if _, err := f.svc.Update(f.ctx, f.owner, id, ArtifactPatch{Access: &level}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Publish(f.ctx, f.member, PublishInput{Artifact: id, Files: []artifact.File{f.upload(t, "a.md", "# changed")}}); err != nil {
		t.Fatalf("member may publish to internal_write: %v", err)
	}
	pw := domain.AccessPublicPassword
	if _, err := f.svc.Update(f.ctx, f.owner, id, ArtifactPatch{Access: &pw}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("public_password without a password must fail")
	}
	if _, err := f.svc.Get(f.ctx, access.Anonymous(), id); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("anonymous must not see internal artifacts")
	}
}

func TestPublishRejectsMissingBlob(t *testing.T) {
	f := newFixture(t)
	_, err := f.svc.Publish(f.ctx, f.owner, PublishInput{Files: []artifact.File{{Path: "a.html", Hash: strings.Repeat("a", 64)}}})
	if !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("got %v", err)
	}
}

func TestSettingsSaveDoesNotRevertConcurrentPublish(t *testing.T) {
	f := newFixture(t)
	file := f.upload(t, "index.html", "<h1>hi</h1>")
	res, err := f.svc.Publish(f.ctx, f.owner, PublishInput{Title: "Race", Files: []artifact.File{file}})
	if err != nil {
		t.Fatal(err)
	}
	id := res.Artifact.ID

	const rounds = 20
	errs := make(chan error, 2*rounds)
	var wg sync.WaitGroup
	for i := range rounds {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, err := f.svc.Publish(f.ctx, f.owner, PublishInput{Artifact: id, Mode: ModeNew, Files: []artifact.File{file}})
			errs <- err
		}()
		go func() {
			defer wg.Done()
			title := fmt.Sprintf("Race %d", i)
			_, err := f.svc.Update(f.ctx, f.owner, id, ArtifactPatch{Title: &title})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	a, err := f.svc.Find(f.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if a.CurrentVersion != rounds+1 {
		t.Fatalf("current version is %d, want %d: a settings save overwrote a newer publish", a.CurrentVersion, rounds+1)
	}
}

func TestPrivateArtifactsOnlyForOwner(t *testing.T) {
	f := newFixture(t)
	res, err := f.svc.Publish(f.ctx, f.owner, PublishInput{Title: "Draft", Access: domain.AccessPrivate, Files: []artifact.File{f.upload(t, "index.html", "<h1>draft</h1>")}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Artifact.Access != domain.AccessPrivate {
		t.Fatalf("access = %s, want private", res.Artifact.Access)
	}
	if _, err := f.svc.Get(f.ctx, f.member, res.Artifact.ID); err == nil {
		t.Fatal("another member must not open a private artifact")
	}
	list, err := f.svc.List(f.ctx, f.member, ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("private artifact listed for another member: %+v", list[0])
	}
	if list, _ := f.svc.List(f.ctx, f.owner, ListFilter{}); len(list) != 1 {
		t.Fatalf("owner should see their private artifact, got %d", len(list))
	}
	internal := domain.AccessInternalView
	if _, err := f.svc.Update(f.ctx, f.owner, res.Artifact.ID, ArtifactPatch{Access: &internal}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Get(f.ctx, f.member, res.Artifact.ID); err != nil {
		t.Fatalf("after sharing internally the member should open it: %v", err)
	}
}
