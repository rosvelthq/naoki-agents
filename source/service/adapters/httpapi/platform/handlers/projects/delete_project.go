package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	deleteproject "naokiagents/service/core/application/usecases/projects/resources/projects/delete"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) DeleteProject(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*deleteproject.UseCase](scope)
	projectID := r.PathValue("projectId")
	_, err = uc.Execute(r.Context(), deleteproject.Command{
		ProjectID: projectID,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
