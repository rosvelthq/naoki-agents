package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	updateproject "naokiagents/service/core/application/usecases/projects/resources/projects/update"
)

func (h *Handler) UpdateProject(w http.ResponseWriter, r *http.Request) {
	var req UpdateProjectRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "name is required")
		return
	}

	resp, err := h.updateProject.Execute(r.Context(), updateproject.Command{
		OrganizationID: h.organizationID(r),
		ProjectID:      r.PathValue("projectId"),
		Name:           req.Name,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, UpdateProjectResponse{
		ID:   resp.ID,
		Name: resp.Name,
	})
}
