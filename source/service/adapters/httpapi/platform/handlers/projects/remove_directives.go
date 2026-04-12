package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	removedirectives "naokiagents/service/core/application/usecases/projects/directives/remove"
)

func (h *Handler) RemoveDirective(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	directiveID := r.PathValue("directiveId")

	_, err := h.removeDirectives.Execute(r.Context(), removedirectives.Command{
		OrganizationID: h.organizationID(r),
		ProjectID:      projectID,
		DirectiveID:    directiveID,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
