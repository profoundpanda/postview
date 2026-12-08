package api

import (
	"net/http"

	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/httpx"
	"github.com/profoundpanda/postview/internal/service"
)

func (a *API) groupRoutes() []route {
	return []route{
		{"GET /api/v1/groups", a.authed(a.listGroups)},
		{"POST /api/v1/admin/groups", a.authed(a.createGroup)},
		{"PATCH /api/v1/admin/groups/{id}", a.authed(a.updateGroup)},
		{"DELETE /api/v1/admin/groups/{id}", a.authed(a.deleteGroup)},
		{"PUT /api/v1/admin/groups/{id}/members", a.authed(a.setGroupMembers)},
		{"PUT /api/v1/artifacts/{ref}/grants", a.authed(a.setGrants)},
	}
}

func (a *API) listGroups(w http.ResponseWriter, r *http.Request) {
	groups, err := a.Groups.List(r.Context(), userFrom(r))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"groups": groups})
}

func (a *API) createGroup(w http.ResponseWriter, r *http.Request) {
	var body service.GroupInput
	if err := httpx.Decode(w, r, 4<<10, &body); err != nil {
		httpx.Error(w, r, err)
		return
	}
	g, err := a.Groups.Create(r.Context(), userFrom(r), body)
	respond(w, r, g, err)
}

func (a *API) updateGroup(w http.ResponseWriter, r *http.Request) {
	var body service.GroupInput
	if err := httpx.Decode(w, r, 4<<10, &body); err != nil {
		httpx.Error(w, r, err)
		return
	}
	g, err := a.Groups.Update(r.Context(), userFrom(r), r.PathValue("id"), body)
	respond(w, r, g, err)
}

func (a *API) deleteGroup(w http.ResponseWriter, r *http.Request) {
	err := a.Groups.Delete(r.Context(), userFrom(r), r.PathValue("id"))
	respond(w, r, map[string]bool{"ok": true}, err)
}

func (a *API) setGroupMembers(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MemberIDs []string `json:"memberIds"`
	}
	if err := httpx.Decode(w, r, 64<<10, &body); err != nil {
		httpx.Error(w, r, err)
		return
	}
	g, err := a.Groups.SetMembers(r.Context(), userFrom(r), r.PathValue("id"), body.MemberIDs)
	respond(w, r, g, err)
}

func (a *API) setGrants(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Grants []domain.Grant `json:"grants"`
	}
	if err := httpx.Decode(w, r, 64<<10, &body); err != nil {
		httpx.Error(w, r, err)
		return
	}
	v, err := a.Artifacts.SetGrants(r.Context(), principal(r), r.PathValue("ref"), body.Grants)
	respond(w, r, v, err)
}
