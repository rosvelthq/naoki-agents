package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	removerepositories "naokiagents/service/core/application/usecases/projects/repositories/remove"
)

func (h *Handler) RemoveRepositories(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	var req RemoveRepositoriesRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	refs := make([]string, len(req.Repositories))
	for i, rr := range req.Repositories {
		refs[i] = rr.Ref
	}

	_, err := h.removeRepos.Execute(r.Context(), removerepositories.Command{
		OrganizationID: h.organizationID(r),
		ProjectID:      projectID,
		Refs:           refs,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
