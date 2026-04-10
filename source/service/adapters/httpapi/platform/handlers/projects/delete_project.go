package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	deleteproject "naokiagents/service/core/application/usecases/projects/delete"
)

func (h *Handler) DeleteProject(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	_, err := h.deleteProject.Execute(r.Context(), deleteproject.Command{
		AccountID: h.accountID(r),
		Name:      name,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
