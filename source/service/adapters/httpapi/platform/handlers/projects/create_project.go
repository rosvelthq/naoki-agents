package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) CreateProject(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*createproject.UseCase](scope)

	var req CreateProjectRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "name is required")
		return
	}

	resp, err := uc.Execute(r.Context(), createproject.Command{
		Name:        req.Name,
		Description: req.Description,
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
