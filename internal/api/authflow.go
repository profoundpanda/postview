package api

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/profoundpanda/postview/internal/auth"
	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/httpx"
)

const (
	authStatePurpose = "auth-state"
	authStateCookie  = "pv_auth_state"
	authStateTTL     = 10 * time.Minute
)

type authState struct {
	Provider string `json:"p"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	Next     string `json:"x"`
	Setup    string `json:"s,omitempty"`
}

func (a *API) callbackURL(provider string) string {
	return a.Config.URL("/auth/" + provider + "/callback")
}

func (a *API) authStart(w http.ResponseWriter, r *http.Request) {
	p, ok := a.Providers.Get(r.PathValue("provider"))
	if !ok || !p.Enabled(r.Context()) {
		http.Error(w, "unknown sign-in provider", http.StatusNotFound)
		return
	}
	st := authState{
		Provider: p.ID(),
		Nonce:    auth.RandomToken(""),
		Verifier: auth.RandomToken(""),
		Next:     safeNext(r.URL.Query().Get("next")),
		Setup:    r.URL.Query().Get("setup"),
	}
	cookie, err := a.Signer.Sign(authStatePurpose, st, authStateTTL)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	target, err := p.AuthURL(r.Context(), auth.AuthRequest{State: st.Nonce, RedirectURI: a.callbackURL(p.ID()), CodeChallenge: auth.PKCEChallenge(st.Verifier)})
	if err != nil {
		a.loginError(w, r, err)
		return
	}
	a.Cookies.Set(w, authStateCookie, cookie, authStateTTL, http.SameSiteLaxMode)
	http.Redirect(w, r, target, http.StatusFound)
}

func (a *API) authCallback(w http.ResponseWriter, r *http.Request) {
	var st authState
	if err := a.Signer.Verify(authStatePurpose, a.Cookies.Get(r, authStateCookie), &st); err != nil ||
		st.Provider != r.PathValue("provider") || st.Nonce != r.URL.Query().Get("state") {
		a.loginError(w, r, errors.New("your sign-in session expired; please try again"))
		return
	}
	a.Cookies.Clear(w, authStateCookie)
	p, ok := a.Providers.Get(st.Provider)
	if !ok {
		http.Error(w, "unknown sign-in provider", http.StatusNotFound)
		return
	}
	ident, err := p.Exchange(r.Context(), r, auth.ExchangeRequest{RedirectURI: a.callbackURL(p.ID()), CodeVerifier: st.Verifier})
	if err != nil {
		a.loginError(w, r, err)
		return
	}
	user, err := a.Accounts.SignIn(r.Context(), *ident, st.Setup)
	if err != nil {
		a.loginError(w, r, err)
		return
	}
	if err := a.Sessions.Create(r.Context(), w, user.ID); err != nil {
		httpx.Error(w, r, err)
		return
	}
	http.Redirect(w, r, st.Next, http.StatusFound)
}

func (a *API) loginError(w http.ResponseWriter, r *http.Request, err error) {
	msg := err.Error()
	var de *domain.Error
	if !errors.As(err, &de) && !strings.Contains(msg, "try again") {
		msg = "sign-in failed: " + msg
	}
	http.Redirect(w, r, "/login?error="+url.QueryEscape(msg), http.StatusFound)
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	if !a.sameOrigin(r) {
		httpx.Error(w, r, domain.ErrForbidden)
		return
	}
	if err := a.Sessions.Destroy(w, r); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handoff sends a signed-in user to an artifact origin with a one-time token.
func (a *API) handoff(w http.ResponseWriter, r *http.Request) {
	to, err := url.Parse(r.URL.Query().Get("to"))
	slug, ok := a.contentSlug(to)
	if err != nil || !ok {
		http.Error(w, "invalid destination", http.StatusBadRequest)
		return
	}
	user, err := a.Sessions.User(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if user == nil {
		a.redirectToLogin(w, r)
		return
	}
	ott, err := a.Handoff.Mint(user.ID, slug)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	dest := a.Config.ContentOrigin(slug) + "/_pv/session?" + url.Values{"ott": {ott}, "to": {safeNext(to.RequestURI())}}.Encode()
	http.Redirect(w, r, dest, http.StatusFound)
}

func (a *API) contentSlug(u *url.URL) (string, bool) {
	if u == nil || u.Scheme != a.Config.BaseURL.Scheme {
		return "", false
	}
	slug, found := strings.CutSuffix(strings.ToLower(u.Host), "."+a.Config.ContentDomain)
	if !found || slug == "" || strings.Contains(slug, ".") {
		return "", false
	}
	return slug, true
}

// safeNext keeps sign-in redirects on this site. Browsers drop tabs and newlines
// from URLs, read a backslash as a slash and resolve dot segments, so "/\t/evil.com",
// "/\\evil.com" or "/..//evil.com" could become "//evil.com". Anything with whitespace,
// control characters, a backslash or a dot segment is refused.
func safeNext(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") ||
		strings.ContainsFunc(next, func(r rune) bool { return r == '\\' || unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return "/"
	}
	u, err := url.Parse(next)
	if err != nil {
		return "/"
	}
	for seg := range strings.SplitSeq(u.Path, "/") {
		if seg == "." || seg == ".." {
			return "/"
		}
	}
	return next
}

type providerView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	StartURL string `json:"startUrl"`
}

type sessionView struct {
	AppName     string         `json:"appName"`
	AppSlug     string         `json:"appSlug"`
	User        *domain.User   `json:"user"`
	Providers   []providerView `json:"providers"`
	SetupNeeded bool           `json:"setupNeeded"`
	// DefaultAccess is what new artifacts get when the publisher doesn't choose, so the dashboard can preselect it.
	DefaultAccess domain.AccessLevel `json:"defaultAccess"`
	// SignInDomains lists the only email domains that can sign in, when POSTVIEW_ALLOWED_DOMAINS sets them.
	SignInDomains []string `json:"signInDomains,omitempty"`
	ContentDomain string   `json:"contentDomain"`
	BaseURL       string   `json:"baseUrl"`
}

func (a *API) session(w http.ResponseWriter, r *http.Request) {
	user, err := a.Authn.Authenticate(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	needed, err := a.Accounts.SetupNeeded(r.Context())
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	view := sessionView{AppName: a.Config.Name, AppSlug: a.Config.Slug(), User: user, Providers: []providerView{}, SetupNeeded: needed, ContentDomain: a.Config.ContentDomain, BaseURL: a.Config.BaseURL.String()}
	cfg, err := a.Settings.Get(r.Context())
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	view.DefaultAccess = cfg.DefaultAccess
	if cfg.DomainsPinned {
		view.SignInDomains = cfg.AllowedDomains
	}
	for _, p := range a.Providers.Enabled(r.Context()) {
		view.Providers = append(view.Providers, providerView{ID: p.ID(), Name: p.Name(), StartURL: "/auth/" + p.ID() + "/start"})
	}
	httpx.JSON(w, http.StatusOK, view)
}
