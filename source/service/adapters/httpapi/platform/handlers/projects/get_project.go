package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	getproject "naokiagents/service/core/application/usecases/projects/resources/projects/get"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) GetProject(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	org := di.MustGet[input.CurrentOrganization](scope)
	uc := di.MustGet[*getproject.UseCase](scope)
	projectID := r.PathValue("projectId")

	resp, err := uc.Execute(r.Context(), getproject.Command{
		ProjectID: projectID,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toGetProjectResponse(org.ID(), &resp))
}
