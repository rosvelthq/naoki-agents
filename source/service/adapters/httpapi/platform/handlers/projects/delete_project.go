package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	deleteproject "naokiagents/service/core/application/usecases/projects/resources/projects/delete"
)

func (h *Handler) DeleteProject(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	_, err := h.deleteProject.Execute(r.Context(), deleteproject.Command{
		OrganizationID: h.organizationID(r),
		ProjectID:      projectID,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
