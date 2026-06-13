package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	getproject "naokiagents/service/core/application/usecases/projects/resources/projects/get"
)

func (h *Handler) GetProject(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	resp, err := h.getProject.Execute(r.Context(), getproject.Command{
		OrganizationID: h.organizationID(r),
		ProjectID:      projectID,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toGetProjectResponse(&resp))
}
