package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	updateproject "naokiagents/service/core/application/usecases/projects/resources/projects/update"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) UpdateProject(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*updateproject.UseCase](scope)

	var req UpdateProjectRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "name is required")
		return
	}

	resp, err := uc.Execute(r.Context(), updateproject.Command{
		ProjectID: r.PathValue("projectId"),
		Name:      req.Name,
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
