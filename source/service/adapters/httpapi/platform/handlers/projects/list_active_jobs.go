package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listactivejobs "naokiagents/service/core/application/usecases/projects/capabilities/jobs/listactive"
)

// ListActiveJobs returns the QUEUED/RUNNING jobs for a project so the
// workbench can rehydrate its "running" indicator after a reload — without
// it, a still-executing naokifile evaluation looks finished on refresh.
func (h *Handler) ListActiveJobs(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	resp, err := h.listActiveJobs.Execute(r.Context(), listactivejobs.Command{
		ProjectID: projectID,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toListActiveJobsResponse(&resp))
}
