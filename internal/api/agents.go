package api

import (
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/profoundpanda/postview/internal/artifact"
	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/httpx"
	"github.com/profoundpanda/postview/internal/oauth"
	"github.com/profoundpanda/postview/skill"
)

func (a *API) agentRoutes() []route {
	return []route{
		{"GET /api/v1/keys", a.authed(a.listKeys)},
		{"POST /api/v1/keys", a.authed(a.createKey)},
		{"DELETE /api/v1/keys/{id}", a.authed(a.revokeKey)},

		{"POST /api/v1/cli/approve", a.authed(a.approveCLI)},
		{"GET /api/v1/cli/poll", a.pollCLI},

		{"GET /api/v1/oauth/consent", a.authed(a.consentInfo)},
		{"POST /api/v1/oauth/consent", a.authed(a.consentDecision)},
		{"GET /api/v1/oauth/clients", a.authed(a.listOAuthClients)},
		{"DELETE /api/v1/oauth/clients/{id}", a.authed(a.revokeOAuthClient)},

		{"PUT /api/v1/uploads/{sig}", a.putUpload},
		{"GET /api/v1/upload-links/{id}", a.authed(a.getUploadLink)},
		{"POST /api/v1/upload-links/{id}", a.authed(a.publishUploadLink)},

		{"GET /api/v1/connect", a.authed(a.connectInfo)},
	}
}

func (a *API) listKeys(w http.ResponseWriter, r *http.Request) {
	keys, err := a.Keys.List(r.Context(), userFrom(r), r.URL.Query().Get("all") == "1")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"keys": keys})
}

func (a *API) createKey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Label string `json:"label"`
		Days  int    `json:"expiresInDays"`
	}
	if err := httpx.Decode(w, r, 4<<10, &body); err != nil {
		httpx.Error(w, r, err)
		return
	}
	key, err := a.Keys.Create(r.Context(), userFrom(r), body.Label, time.Duration(body.Days)*24*time.Hour)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, key)
}

func (a *API) revokeKey(w http.ResponseWriter, r *http.Request) {
	a.noContent(w, r, a.Keys.Revoke(r.Context(), userFrom(r), r.PathValue("id")))
}

func (a *API) approveCLI(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code   string `json:"code"`
		Device string `json:"device"`
	}
	if err := httpx.Decode(w, r, 4<<10, &body); err != nil {
		httpx.Error(w, r, err)
		return
	}
	a.noContent(w, r, a.CLILogins.Approve(r.Context(), userFrom(r), body.Code, body.Device))
}

func (a *API) pollCLI(w http.ResponseWriter, r *http.Request) {
	key, user := a.CLILogins.Collect(r.URL.Query().Get("code"))
	if key == nil {
		httpx.JSON(w, http.StatusAccepted, map[string]string{"status": "pending"})
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"apiKey": key.Key, "user": user})
}

func (a *API) consentInfo(w http.ResponseWriter, r *http.Request) {
	req := oauth.AuthorizeRequestFrom(r.URL.Query())
	client, err := a.OAuth.Validate(r.Context(), req)
	if errors.Is(err, oauth.ErrBadClient) {
		httpx.Error(w, r, domain.NewError(domain.ErrInvalid, "this app isn't registered here, or its redirect address doesn't match"))
		return
	}
	var oe *oauth.Error
	if errors.As(err, &oe) {
		httpx.JSON(w, http.StatusOK, map[string]any{"error": oe, "redirect": oauth.ErrorRedirect(req, oe)})
		return
	}
	redirect, _ := url.Parse(req.RedirectURI)
	httpx.JSON(w, http.StatusOK, map[string]any{"client": map[string]string{"name": client.Name, "redirectHost": redirect.Host}})
}

func (a *API) consentDecision(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Query   string `json:"query"`
		Approve bool   `json:"approve"`
	}
	if err := httpx.Decode(w, r, 16<<10, &body); err != nil {
		httpx.Error(w, r, err)
		return
	}
	q, err := url.ParseQuery(body.Query)
	if err != nil {
		httpx.Error(w, r, domain.ErrInvalid)
		return
	}
	req := oauth.AuthorizeRequestFrom(q)
	if !body.Approve {
		if _, err := a.OAuth.Validate(r.Context(), req); errors.Is(err, oauth.ErrBadClient) {
			httpx.Error(w, r, domain.ErrInvalid)
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"redirect": oauth.DenyURL(req)})
		return
	}
	redirect, err := a.OAuth.Approve(r.Context(), userFrom(r), req)
	if err != nil {
		var oe *oauth.Error
		if errors.As(err, &oe) {
			httpx.JSON(w, http.StatusOK, map[string]string{"redirect": oauth.ErrorRedirect(req, oe)})
			return
		}
		httpx.Error(w, r, domain.NewError(domain.ErrInvalid, err.Error()))
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"redirect": redirect})
}

func (a *API) listOAuthClients(w http.ResponseWriter, r *http.Request) {
	clients, err := a.OAuth.Clients(r.Context(), userFrom(r))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"clients": clients})
}

func (a *API) revokeOAuthClient(w http.ResponseWriter, r *http.Request) {
	a.noContent(w, r, a.OAuth.RevokeClient(r.Context(), userFrom(r), r.PathValue("id")))
}

// putUpload receives a file at a signed URL handed out by the begin_upload tool.
func (a *API) putUpload(w http.ResponseWriter, r *http.Request) {
	n, err := a.Uploads.PutSigned(r.PathValue("sig"), r.Body)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]int64{"bytes": n})
}

func (a *API) getUploadLink(w http.ResponseWriter, r *http.Request) {
	link, err := a.Uploads.Link(principal(r), r.PathValue("id"))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, link)
}

func (a *API) publishUploadLink(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Files []artifact.File `json:"files"`
	}
	if err := httpx.Decode(w, r, 4<<20, &body); err != nil {
		httpx.Error(w, r, err)
		return
	}
	res, err := a.Uploads.PublishLink(r.Context(), principal(r), r.PathValue("id"), body.Files)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (a *API) connectInfo(w http.ResponseWriter, r *http.Request) {
	info := map[string]any{"mcpUrl": a.Config.URL("/mcp"), "baseUrl": a.Config.BaseURL.String(), "skillUrl": a.Config.URL("/skill/SKILL.md"), "skillZipUrl": a.Config.URL("/skill/skill.zip"), "skillName": skill.Name(a.Config.Slug()),
		"pluginUrl": a.Config.URL("/plugin/plugin.zip"), "marketplaceUrl": a.Config.URL("/plugin/marketplace.json")}
	if a.Activity != nil {
		if seen, ok := a.Activity.LastSeen(userFrom(r).ID); ok {
			info["lastSeen"] = seen
		}
	}
	httpx.JSON(w, http.StatusOK, info)
}
