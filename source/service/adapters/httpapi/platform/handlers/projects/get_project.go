package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	getproject "naokiagents/service/core/application/usecases/projects/get"
)

func (h *Handler) GetProject(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	resp, err := h.getProject.Execute(r.Context(), getproject.Command{
		AccountID: h.accountID(r),
		Name:      name,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toGetProjectResponse(resp))
}
