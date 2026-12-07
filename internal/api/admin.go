package api

import (
	"net/http"

	"github.com/profoundpanda/postview/internal/httpx"
	"github.com/profoundpanda/postview/internal/service"
)

func (a *API) adminRoutes() []route {
	return []route{
		{"GET /api/v1/admin/overview", a.authed(a.adminOverview)},
		{"GET /api/v1/admin/settings", a.authed(a.adminSettings)},
		{"PATCH /api/v1/admin/settings", a.authed(a.adminUpdateSettings)},
		{"GET /api/v1/admin/artifacts", a.authed(a.adminArtifacts)},
		{"GET /api/v1/admin/backups", a.authed(a.adminBackups)},
		{"POST /api/v1/admin/backups", a.authed(a.adminRunBackup)},
	}
}

func (a *API) adminOverview(w http.ResponseWriter, r *http.Request) {
	o, err := a.Admin.Overview(r.Context(), userFrom(r))
	respond(w, r, o, err)
}

func (a *API) adminSettings(w http.ResponseWriter, r *http.Request) {
	s, err := a.Admin.Settings(r.Context(), userFrom(r))
	respond(w, r, s, err)
}

func (a *API) adminUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var patch service.SettingsPatch
	if err := httpx.Decode(w, r, 64<<10, &patch); err != nil {
		httpx.Error(w, r, err)
		return
	}
	s, err := a.Admin.UpdateSettings(r.Context(), userFrom(r), patch)
	respond(w, r, s, err)
}

func (a *API) adminArtifacts(w http.ResponseWriter, r *http.Request) {
	list, err := a.Admin.Artifacts(r.Context(), userFrom(r))
	respond(w, r, map[string]any{"artifacts": list}, err)
}

func (a *API) adminBackups(w http.ResponseWriter, r *http.Request) {
	snapshots, err := a.Backups.Snapshots(r.Context(), userFrom(r))
	body := map[string]any{"status": a.Backups.Status(r.Context()), "snapshots": snapshots}
	if err != nil {
		body["targetError"] = err.Error()
		err = nil
	}
	respond(w, r, body, err)
}

func (a *API) adminRunBackup(w http.ResponseWriter, r *http.Request) {
	if err := a.Backups.Start(userFrom(r)); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusAccepted, a.Backups.Status(r.Context()))
}

func respond(w http.ResponseWriter, r *http.Request, body any, err error) {
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, body)
}
