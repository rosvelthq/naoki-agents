package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	addrepositories "naokiagents/service/core/application/usecases/projects/repositories/add"
)

func (h *Handler) AddRepositories(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	var req AddRepositoriesRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	refs := make([]addrepositories.RepoRef, len(req.Repositories))
	for i, rr := range req.Repositories {
		localPath, remote := parseRepositoryRef(rr.Ref)
		bb := rr.BaseBranch
		if bb == "" {
			bb = "main"
		}
		refs[i] = addrepositories.RepoRef{LocalPath: localPath, Remote: remote, BaseBranch: bb}
	}

	resp, err := h.addRepos.Execute(r.Context(), addrepositories.Command{
		OrganizationID: h.organizationID(r),
		ProjectID:      projectID,
		Repos:          refs,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toReposResponse(&resp))
}
