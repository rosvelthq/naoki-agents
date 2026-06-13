package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
)

func (h *Handler) CreateProject(w http.ResponseWriter, r *http.Request) {
	var req CreateProjectRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "name is required")
		return
	}

	resp, err := h.createProject.Execute(r.Context(), createproject.Command{
		OrganizationID: h.organizationID(r),
		Name:           req.Name,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, CreateProjectResponse{
		ID:           resp.ID,
		Name:         resp.Name,
		TrackerAlias: resp.TrackerAlias,
	})
}
