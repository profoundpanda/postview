package api

import (
	"net/http"
	"strconv"

	"github.com/profoundpanda/postview/internal/httpx"
)

func (a *API) dataRoutes() []route {
	return []route{
		{"GET /api/v1/artifacts/{ref}/data", a.authed(a.getData)},
		{"DELETE /api/v1/artifacts/{ref}/data", a.authed(a.resetData)},
	}
}

func (a *API) getData(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	data, err := a.Data.Dump(r.Context(), principal(r), r.PathValue("ref"), r.URL.Query().Get("collection"), limit)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": data})
}

func (a *API) resetData(w http.ResponseWriter, r *http.Request) {
	a.noContent(w, r, a.Data.Reset(r.Context(), principal(r), r.PathValue("ref")))
}
