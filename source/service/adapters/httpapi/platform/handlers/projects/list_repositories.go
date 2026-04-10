package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listrepositories "naokiagents/service/core/application/usecases/projects/repositories/list"
)

func (h *Handler) ListRepositories(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	resp, err := h.listRepos.Execute(r.Context(), listrepositories.Command{
		AccountID:   h.accountID(r),
		ProjectName: name,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toListReposResponse(resp))
}
