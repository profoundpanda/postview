// Package api serves the app origin's JSON API and browser auth flows.
package api

import (
	"context"
	"net/http"
	"net/url"

	"github.com/profoundpanda/postview/internal/auth"
	"github.com/profoundpanda/postview/internal/config"
	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/httpx"
	"github.com/profoundpanda/postview/internal/oauth"
	"github.com/profoundpanda/postview/internal/service"
	"github.com/profoundpanda/postview/internal/settings"
)

type Deps struct {
	Config    *config.Config
	Settings  *settings.Service
	Signer    *auth.Signer
	Cookies   auth.Cookies
	Sessions  *auth.Sessions
	Handoff   *auth.Handoff
	Providers *auth.Registry
	Authn     auth.Authenticator
	Accounts  *service.Accounts
	Audit     *service.Auditor
	Setup     *service.Setup
	Artifacts *service.Artifacts
	Tags      *service.Tags
	Groups    *service.Groups
	Keys      *service.Keys
	CLILogins *service.CLILogins
	Uploads   *service.Uploads
	OAuth     *oauth.Server
	Activity  *service.Activity
	Data      *service.Data
	Admin     *service.Admin
	Backups   *service.Backups
}

type API struct{ Deps }

func New(d Deps) *API { return &API{Deps: d} }

type route struct {
	pattern string
	handler http.HandlerFunc
}

func (a *API) Register(mux *http.ServeMux) {
	for _, r := range a.allRoutes() {
		mux.HandleFunc(r.pattern, r.handler)
	}
}

func (a *API) allRoutes() []route {
	routes := append(a.routes(), a.artifactRoutes()...)
	routes = append(routes, a.dataRoutes()...)
	routes = append(routes, a.adminRoutes()...)
	routes = append(routes, a.tagRoutes()...)
	routes = append(routes, a.groupRoutes()...)
	return append(routes, a.agentRoutes()...)
}

func (a *API) routes() []route {
	return []route{
		{"GET /auth/{provider}/start", a.authStart},
		{"GET /auth/{provider}/callback", a.authCallback},
		{"POST /auth/logout", a.logout},
		{"GET /auth/handoff", a.handoff},

		{"GET /api/v1/session", a.session},
		{"GET /api/v1/setup", a.setupStatus},
		{"POST /api/v1/setup", a.setupSave},

		{"GET /api/v1/people", a.authed(a.listPeople)},
		{"POST /api/v1/invites", a.authed(a.createInvite)},
		{"DELETE /api/v1/invites/{email}", a.authed(a.revokeInvite)},
		{"PATCH /api/v1/users/{id}", a.authed(a.updateUser)},
		{"GET /api/v1/audit", a.authed(a.listAudit)},
	}
}

type ctxKey struct{}

func withUser(ctx context.Context, u *domain.User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}

func userFrom(r *http.Request) *domain.User {
	u, _ := r.Context().Value(ctxKey{}).(*domain.User)
	return u
}

// authed requires a signed-in user and rejects cross-site state-changing requests.
func (a *API) authed(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.sameOrigin(r) {
			httpx.Error(w, r, domain.NewError(domain.ErrForbidden, "cross-site request refused"))
			return
		}
		u, err := a.Authn.Authenticate(r)
		if err != nil {
			httpx.Error(w, r, err)
			return
		}
		if u == nil {
			httpx.Error(w, r, domain.ErrUnauthorized)
			return
		}
		h(w, r.WithContext(withUser(r.Context(), u)))
	}
}

// sameOrigin allows safe methods, bearer-authenticated calls and requests whose
// Origin is the app itself.
func (a *API) sameOrigin(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	if r.Header.Get("Authorization") != "" {
		return true
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return r.Header.Get("Sec-Fetch-Site") != "cross-site"
	}
	u, err := url.Parse(origin)
	return err == nil && u.Scheme == a.Config.BaseURL.Scheme && u.Host == a.Config.BaseURL.Host
}

func (a *API) redirectToLogin(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
}
