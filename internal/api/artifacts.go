package api

import (
	"net/http"

	"github.com/profoundpanda/postview/internal/access"
	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/httpx"
	"github.com/profoundpanda/postview/internal/service"
)

func principal(r *http.Request) access.Principal { return access.For(userFrom(r)) }

func (a *API) artifactRoutes() []route {
	return []route{
		{"GET /api/v1/artifacts", a.authed(a.listArtifacts)},
		{"POST /api/v1/artifacts/negotiate", a.authed(a.negotiate)},
		{"PUT /api/v1/blobs/{hash}", a.authed(a.uploadBlob)},
		{"POST /api/v1/artifacts/publish", a.authed(a.publish)},
		{"GET /api/v1/artifacts/{ref}", a.authed(a.getArtifact)},
		{"PATCH /api/v1/artifacts/{ref}", a.authed(a.updateArtifact)},
		{"DELETE /api/v1/artifacts/{ref}", a.authed(a.trashArtifact)},
		{"POST /api/v1/artifacts/{ref}/untrash", a.authed(a.untrashArtifact)},
		{"GET /api/v1/artifacts/{ref}/versions", a.authed(a.listVersions)},
		{"GET /api/v1/artifacts/{ref}/password", a.authed(a.artifactPassword)},
		{"POST /api/v1/artifacts/{ref}/restore", a.authed(a.restoreVersion)},
		{"POST /api/v1/artifacts/{ref}/revisions/{rev}/restore", a.authed(a.restoreRevision)},
	}
}

func (a *API) listArtifacts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := a.Artifacts.List(r.Context(), principal(r), service.ListFilter{Mine: q.Get("mine") == "1", Query: q.Get("q"), Tags: q["tag"], Deleted: q.Get("trash") == "1"})
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"artifacts": list})
}

type negotiateRequest struct {
	Files []struct {
		Hash string `json:"hash"`
	} `json:"files"`
}

func (a *API) negotiate(w http.ResponseWriter, r *http.Request) {
	var body negotiateRequest
	if err := httpx.Decode(w, r, 4<<20, &body); err != nil {
		httpx.Error(w, r, err)
		return
	}
	hashes := make([]string, len(body.Files))
	for i, f := range body.Files {
		hashes[i] = f.Hash
	}
	missing, err := a.Artifacts.Missing(r.Context(), principal(r), hashes)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"missing": missing, "uploadUrl": "/api/v1/blobs/{hash}", "maxBytes": a.Artifacts.MaxUploadBytes(r.Context())})
}

func (a *API) uploadBlob(w http.ResponseWriter, r *http.Request) {
	limit := a.Artifacts.MaxUploadBytes(r.Context())
	if r.ContentLength > limit {
		httpx.Error(w, r, domain.NewError(domain.ErrTooLarge, "file is larger than the upload limit"))
		return
	}
	n, err := a.Artifacts.Upload(r.Context(), principal(r), r.PathValue("hash"), http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"hash": r.PathValue("hash"), "size": n})
}

func (a *API) publish(w http.ResponseWriter, r *http.Request) {
	var in service.PublishInput
	if err := httpx.Decode(w, r, 8<<20, &in); err != nil {
		httpx.Error(w, r, err)
		return
	}
	res, err := a.Artifacts.Publish(r.Context(), principal(r), in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	status := http.StatusOK
	if res.Created {
		status = http.StatusCreated
	}
	httpx.JSON(w, status, res)
}

func (a *API) artifactPassword(w http.ResponseWriter, r *http.Request) {
	password, err := a.Artifacts.RevealPassword(r.Context(), principal(r), r.PathValue("ref"))
	respond(w, r, map[string]string{"password": password}, err)
}

func (a *API) getArtifact(w http.ResponseWriter, r *http.Request) {
	v, err := a.Artifacts.Get(r.Context(), principal(r), r.PathValue("ref"))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

func (a *API) updateArtifact(w http.ResponseWriter, r *http.Request) {
	var patch service.ArtifactPatch
	if err := httpx.Decode(w, r, 16<<10, &patch); err != nil {
		httpx.Error(w, r, err)
		return
	}
	v, err := a.Artifacts.Update(r.Context(), principal(r), r.PathValue("ref"), patch)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

func (a *API) trashArtifact(w http.ResponseWriter, r *http.Request) {
	a.noContent(w, r, a.Artifacts.Archive(r.Context(), principal(r), r.PathValue("ref")))
}

func (a *API) untrashArtifact(w http.ResponseWriter, r *http.Request) {
	a.noContent(w, r, a.Artifacts.Unarchive(r.Context(), principal(r), r.PathValue("ref")))
}

func (a *API) noContent(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) listVersions(w http.ResponseWriter, r *http.Request) {
	versions, err := a.Artifacts.Versions(r.Context(), principal(r), r.PathValue("ref"))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"versions": versions})
}

func (a *API) restoreVersion(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version int `json:"version"`
	}
	if err := httpx.Decode(w, r, 1<<10, &body); err != nil {
		httpx.Error(w, r, err)
		return
	}
	res, err := a.Artifacts.Restore(r.Context(), principal(r), r.PathValue("ref"), body.Version)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (a *API) restoreRevision(w http.ResponseWriter, r *http.Request) {
	res, err := a.Artifacts.RestoreRevision(r.Context(), principal(r), r.PathValue("ref"), r.PathValue("rev"))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}
