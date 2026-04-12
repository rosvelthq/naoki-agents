package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	createproject "naokiagents/service/core/application/usecases/projects/create"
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
	if req.BaseBranch == "" {
		req.BaseBranch = "main"
	}

	resp, err := h.createProject.Execute(r.Context(), createproject.Command{
		OrganizationID: h.organizationID(r),
		Name:           req.Name,
		BaseBranch:     req.BaseBranch,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, CreateProjectResponse{
		Name:         resp.Name,
		BaseBranch:   resp.BaseBranch,
		TrackerAlias: resp.TrackerAlias,
	})
}
