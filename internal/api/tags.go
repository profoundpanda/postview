package api

import (
	"net/http"

	"github.com/profoundpanda/postview/internal/httpx"
)

func (a *API) tagRoutes() []route {
	return []route{
		{"GET /api/v1/tags", a.authed(a.listTags)},
		{"POST /api/v1/tags", a.authed(a.createTag)},
		{"PATCH /api/v1/tags/{name}", a.authed(a.renameTag)},
		{"DELETE /api/v1/admin/tags/{name}", a.authed(a.deleteTag)},
	}
}

func (a *API) listTags(w http.ResponseWriter, r *http.Request) {
	tags, err := a.Tags.List(r.Context(), userFrom(r))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"tags": tags})
}

func (a *API) createTag(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := httpx.Decode(w, r, 4<<10, &body); err != nil {
		httpx.Error(w, r, err)
		return
	}
	t, err := a.Tags.Create(r.Context(), userFrom(r), body.Name)
	respond(w, r, t, err)
}

func (a *API) renameTag(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := httpx.Decode(w, r, 4<<10, &body); err != nil {
		httpx.Error(w, r, err)
		return
	}
	err := a.Tags.Rename(r.Context(), userFrom(r), r.PathValue("name"), body.Name)
	respond(w, r, map[string]bool{"ok": true}, err)
}

func (a *API) deleteTag(w http.ResponseWriter, r *http.Request) {
	err := a.Tags.Delete(r.Context(), userFrom(r), r.PathValue("name"))
	respond(w, r, map[string]bool{"ok": true}, err)
}
