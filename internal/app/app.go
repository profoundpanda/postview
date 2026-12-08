// Package app is the composition root: it builds every component from config and
// runs the HTTP servers and background jobs.
package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/profoundpanda/postview/internal/access"
	"github.com/profoundpanda/postview/internal/api"
	"github.com/profoundpanda/postview/internal/appdata"
	"github.com/profoundpanda/postview/internal/auth"
	"github.com/profoundpanda/postview/internal/auth/devlogin"
	"github.com/profoundpanda/postview/internal/auth/google"
	"github.com/profoundpanda/postview/internal/backup"
	"github.com/profoundpanda/postview/internal/blob"
	blobfs "github.com/profoundpanda/postview/internal/blob/fs"
	"github.com/profoundpanda/postview/internal/config"
	"github.com/profoundpanda/postview/internal/content"
	"github.com/profoundpanda/postview/internal/datahttp"
	"github.com/profoundpanda/postview/internal/diskguard"
	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/httpx"
	"github.com/profoundpanda/postview/internal/lock"
	"github.com/profoundpanda/postview/internal/mcpserver"
	"github.com/profoundpanda/postview/internal/oauth"
	"github.com/profoundpanda/postview/internal/server"
	"github.com/profoundpanda/postview/internal/service"
	"github.com/profoundpanda/postview/internal/settings"
	"github.com/profoundpanda/postview/internal/store"
	"github.com/profoundpanda/postview/internal/store/sqlite"
	"github.com/profoundpanda/postview/internal/version"
	"github.com/profoundpanda/postview/jsruntime"
	"github.com/profoundpanda/postview/sdk"
	"github.com/profoundpanda/postview/skill"
	"github.com/profoundpanda/postview/web"
)

type App struct {
	cfg       *config.Config
	lock      *lock.Lock
	store     store.Store
	blobs     blob.Store
	settings  *settings.Service
	accounts  *service.Accounts
	artifacts *service.Artifacts
	uploads   *service.Uploads
	data      *service.Data
	backups   *service.Backups
	disk      *diskguard.Guard
	writes    limiterCache
	handler   http.Handler
	jobs      []job
	closers   []func() error
}

type job struct {
	name     string
	interval time.Duration
	run      func(ctx context.Context) error
}

func New(ctx context.Context, cfg *config.Config) (*App, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return nil, err
	}
	l, err := lock.Acquire(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	a := &App{cfg: cfg, lock: l}
	if err := a.init(ctx); err != nil {
		a.Close()
		return nil, err
	}
	return a, nil
}

func (a *App) init(ctx context.Context) error {
	secret, err := loadSecret(a.cfg.Secret, a.cfg.DataDir)
	if err != nil {
		return err
	}
	st, err := sqlite.Open(ctx, filepath.Join(a.cfg.DataDir, "meta.db"))
	if err != nil {
		return err
	}
	a.store = st
	a.closers = append(a.closers, st.Close)
	if a.blobs, err = blobfs.New(filepath.Join(a.cfg.DataDir, "blobs")); err != nil {
		return err
	}

	a.settings = settings.NewService(st, a.cfg.Secrets())
	signer := auth.NewSigner(secret)
	cookies := auth.Cookies{Secure: a.cfg.Secure()}
	sessions := auth.NewSessions(permittedUsers{st, a.settings}, cookies, a.sessionTTL)
	handoff := auth.NewHandoff(signer, auth.NewNonces(), cookies)
	providers := []auth.Provider{google.New(a.settings)}
	if a.cfg.DevLogin {
		providers = append(providers, devlogin.New(a.cfg.URL("/auth/dev/login")))
	}
	audit := service.NewAuditor(st)
	a.accounts = service.NewAccounts(st, a.settings, audit)
	a.disk = diskguard.New(a.cfg.DataDir)
	conv := converter(a.cfg)
	a.artifacts = service.NewArtifacts(service.ArtifactsDeps{
		Store:      st,
		Blobs:      a.blobs,
		Kinds:      kinds(conv),
		Policy:     access.DefaultPolicy(),
		Settings:   a.settings,
		Audit:      audit,
		ContentURL: a.cfg.ContentOrigin,
		Guard:      a.disk,
		Sealer:     auth.NewSealer(secret),
	})
	engine, err := appdata.NewEngine(filepath.Join(a.cfg.DataDir, "apps"), a.dataLimits)
	if err != nil {
		return err
	}
	a.closers = append(a.closers, engine.Close)
	a.data = service.NewData(engine, a.artifacts, st)
	a.artifacts.SetData(a.data)

	a.backups = service.NewBackups(a.settings, st, backup.Sources{
		Meta: st, Apps: engine, Blobs: a.blobs, TempDir: filepath.Join(a.cfg.DataDir, "tmp"), Version: version.Version,
	}, audit)
	admin := service.NewAdmin(st, a.settings, a.artifacts, a.data, a.backups, a.disk, audit, service.Features{
		Version: version.Version, DevLogin: a.cfg.DevLogin, DeckPreviews: conv != nil, DataDir: a.cfg.DataDir,
	})

	keys := service.NewKeys(st, audit)
	tags := service.NewTags(st, audit)
	groups := service.NewGroups(st, audit)
	bearer := auth.NewBearer(permittedUsers{st, a.settings})
	activity := service.NewActivity()
	if a.uploads, err = service.NewUploads(filepath.Join(a.cfg.DataDir, "tmp", "uploads"), a.artifacts, signer, a.cfg.URL); err != nil {
		return err
	}
	oauthServer := oauth.New(permittedUsers{st, a.settings}, a.cfg.BaseURL.String(), a.cfg.URL("/mcp"), audit)
	mcp := mcpserver.New(mcpserver.Deps{
		Artifacts:           a.artifacts,
		Tags:                tags,
		Groups:              groups,
		Uploads:             a.uploads,
		Bearer:              bearer,
		Data:                a.data,
		ResourceMetadataURL: oauthServer.ResourceMetadataURL(),
		DashboardURL:        a.cfg.URL,
		Activity:            activity,
		DeckPreviews:        conv != nil,
		Name:                a.cfg.Name,
	})

	contentServer := content.New(content.Deps{
		Config:    a.cfg,
		Artifacts: a.artifacts,
		Blobs:     a.blobs,
		Handoff:   handoff,
		Assets:    content.Mounts{"": sdk.FS(), "runtime": jsruntime.FS()},
		Data:      datahttp.New(a.data, a.writeLimiter),
	})

	mux := http.NewServeMux()
	api.New(api.Deps{
		Config:    a.cfg,
		Settings:  a.settings,
		Signer:    signer,
		Cookies:   cookies,
		Sessions:  sessions,
		Handoff:   handoff,
		Providers: auth.NewRegistry(providers...),
		Authn:     auth.Chain(bearer.APIKeysOnly(), sessions),
		Accounts:  a.accounts,
		Audit:     audit,
		Setup:     service.NewSetup(a.cfg, a.accounts, a.settings),
		Artifacts: a.artifacts,
		Tags:      tags,
		Groups:    groups,
		Keys:      keys,
		CLILogins: service.NewCLILogins(keys),
		Uploads:   a.uploads,
		OAuth:     oauthServer,
		Activity:  activity,
		Data:      a.data,
		Admin:     admin,
		Backups:   a.backups,
	}).Register(mux)
	oauthServer.Routes(mux, sessions.User, "/oauth/consent")
	mux.Handle("/mcp", mcp.Handler())
	mux.HandleFunc("GET /skill/SKILL.md", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="SKILL.md"`)
		w.Write(skill.Render(a.cfg.Name, a.cfg.Slug()))
	})
	instance := skill.Instance{
		Name: a.cfg.Name, Slug: a.cfg.Slug(), BaseURL: a.cfg.BaseURL.String(),
		MCPURL: a.cfg.URL("/mcp"), ZipURL: a.cfg.URL("/plugin/plugin.zip"), Release: version.Version,
	}
	mux.HandleFunc("GET /plugin/plugin.zip", func(w http.ResponseWriter, r *http.Request) {
		data, err := skill.Plugin(instance)
		if err != nil {
			httpx.Error(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+skill.Name(instance.Slug)+`.zip"`)
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(data)
	})
	mux.HandleFunc("GET /plugin/marketplace.json", func(w http.ResponseWriter, r *http.Request) {
		data, err := skill.Plugin(instance)
		if err == nil {
			data, err = skill.Marketplace(instance, data)
		}
		if err != nil {
			httpx.Error(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(data)
	})
	mux.HandleFunc("GET /skill/skill.zip", func(w http.ResponseWriter, r *http.Request) {
		data, err := skill.Zip(a.cfg.Name, a.cfg.Slug())
		if err != nil {
			httpx.Error(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+skill.Name(a.cfg.Slug())+`-skill.zip"`)
		w.Write(data)
	})
	if a.cfg.DevLogin {
		mux.HandleFunc("GET /auth/dev/login", devlogin.LoginForm(a.cfg.URL("/auth/dev/callback")))
	}
	dashboard, err := a.dashboard()
	if err != nil {
		return err
	}
	unknownAPI := func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, r, domain.NewError(domain.ErrNotFound, "no such API route: "+r.Method+" "+r.URL.Path))
	}
	mux.HandleFunc("/api", unknownAPI)
	mux.HandleFunc("/api/", unknownAPI)
	mux.Handle("/", server.SPA(dashboard))

	a.handler = server.New(a.cfg, mux, contentServer, a.ready)
	a.jobs = append(a.jobs,
		job{name: "expire-sessions", interval: time.Hour, run: a.expireCredentials},
		job{name: "prune-revisions", interval: 6 * time.Hour, run: a.pruneRevisions},
		job{name: "sweep-uploads", interval: 15 * time.Minute, run: a.uploads.Sweep},
		job{name: "scheduled-backup", interval: 10 * time.Minute, run: a.backups.RunIfDue},
		job{name: "collect-files", interval: 24 * time.Hour, run: a.collectGarbage},
		job{name: "close-idle-app-data", interval: time.Minute, run: func(ctx context.Context) error { return engine.CloseIdle(ctx, 10*time.Minute) }},
	)
	return a.announceSetup(ctx)
}

func (a *App) sessionTTL(ctx context.Context) time.Duration {
	s, err := a.settings.Get(ctx)
	if err != nil || s.SessionDays <= 0 {
		return 30 * 24 * time.Hour
	}
	return time.Duration(s.SessionDays) * 24 * time.Hour
}

func (a *App) announceSetup(ctx context.Context) error {
	token, err := a.accounts.IssueSetupToken(ctx)
	if err != nil || token == "" {
		return err
	}
	link := a.cfg.URL("/setup?token=" + token)
	slog.Warn("instance is not set up yet; open the setup link to finish", "setup_url", link)
	fmt.Fprintf(os.Stderr, "\n  Finish setting up %s: %s\n\n", a.cfg.Name, link)
	return nil
}

func (a *App) expireCredentials(ctx context.Context) error {
	now := time.Now()
	return errors.Join(a.store.DeleteExpiredSessions(ctx, now), a.store.DeleteExpiredOAuth(ctx, now))
}

const revisionRetention = 30 * 24 * time.Hour

func (a *App) pruneRevisions(ctx context.Context) error {
	return a.store.DeleteRevisionsBefore(ctx, time.Now().Add(-revisionRetention))
}

func (a *App) collectGarbage(ctx context.Context) error {
	n, err := a.artifacts.CollectGarbage(ctx, 24*time.Hour)
	if n > 0 {
		slog.Info("deleted unused files", "count", n)
	}
	return err
}

func (a *App) ready(ctx context.Context) error {
	_, err := a.store.CountUsers(ctx)
	return err
}

func (a *App) slugExists(ctx context.Context, slug string) bool {
	if slug == service.ProbeSlug {
		return true
	}
	art, err := a.store.GetArtifactBySlug(ctx, slug)
	return err == nil && art.DeletedAt == nil
}

func (a *App) Handler() http.Handler { return a.handler }

func (a *App) Run(ctx context.Context) error {
	srv := &http.Server{
		Addr:              a.cfg.ListenAddr,
		Handler:           a.handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errc := make(chan error, 2)
	if a.cfg.InternalListenAddr != "" {
		internal := &http.Server{Addr: a.cfg.InternalListenAddr, Handler: server.Internal(a.cfg, a.slugExists), ReadHeaderTimeout: 5 * time.Second}
		go func() { errc <- internal.ListenAndServe() }()
		defer internal.Close()
	}
	go func() {
		slog.Info("postview listening", "addr", a.cfg.ListenAddr, "url", a.cfg.BaseURL.String(), "content_domain", a.cfg.ContentDomain)
		errc <- srv.ListenAndServe()
	}()
	for _, j := range a.jobs {
		go runJob(ctx, j)
	}
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		slog.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
	}
	return nil
}

func runJob(ctx context.Context, j job) {
	t := time.NewTicker(j.interval)
	defer t.Stop()
	for {
		if err := j.run(ctx); err != nil && ctx.Err() == nil {
			slog.Error("background job failed", "job", j.name, "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (a *App) Close() error {
	var errs []error
	for i := len(a.closers) - 1; i >= 0; i-- {
		errs = append(errs, a.closers[i]())
	}
	if a.lock != nil {
		errs = append(errs, a.lock.Release())
	}
	return errors.Join(errs...)
}

func (a *App) dashboard() (fs.FS, error) {
	if a.cfg.DashboardDir == "" {
		return web.Dist(), nil
	}
	dir := dashboardDir(a.cfg.DashboardDir)
	if _, err := fs.Stat(dir, "index.html"); err != nil {
		return nil, fmt.Errorf("POSTVIEW_DASHBOARD_DIR %q must contain index.html: %w", a.cfg.DashboardDir, err)
	}
	return dir, nil
}

// dashboardDir serves a custom dashboard to anyone, signed in or not, so it hides
// dotfiles such as .env or .git and follows no symlinks: a link could point at a
// dotfile, or outside the folder. It opens the folder by path on every request, so
// replacing it needs no restart.
type dashboardDir string

func (d dashboardDir) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	root, err := os.OpenRoot(string(d))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if name != "." {
		parts := strings.Split(name, "/")
		for i, part := range parts {
			if strings.HasPrefix(part, ".") {
				return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
			}
			info, err := root.Lstat(strings.Join(parts[:i+1], "/"))
			if err != nil {
				return nil, err
			}
			if info.Mode()&fs.ModeSymlink != 0 {
				return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
			}
		}
	}
	return root.Open(name)
}
