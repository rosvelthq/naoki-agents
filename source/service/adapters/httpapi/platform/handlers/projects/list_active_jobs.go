package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	listactivejobs "naokiagents/service/core/application/usecases/projects/capabilities/jobs/listactive"
	"naokiagents/service/infrastructure/di"
)

// ListActiveJobs returns the QUEUED/RUNNING jobs for a project so the
// workbench can rehydrate its "running" indicator after a reload — without
// it, a still-executing naokifile evaluation looks finished on refresh.
func (h *Handler) ListActiveJobs(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	projectID := r.PathValue("projectId")
	resp, err := di.MustGet[*listactivejobs.UseCase](scope).Execute(r.Context(), listactivejobs.Command{
		ProjectID: projectID,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toListActiveJobsResponse(&resp))
}
