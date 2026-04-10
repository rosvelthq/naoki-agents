package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listprojects "naokiagents/service/core/application/usecases/projects/list"
)

func (h *Handler) ListProjects(w http.ResponseWriter, r *http.Request) {
	resp, err := h.listProjects.Execute(r.Context(), listprojects.Command{
		AccountID: h.accountID(r),
	})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toListProjectsResponse(resp))
}
