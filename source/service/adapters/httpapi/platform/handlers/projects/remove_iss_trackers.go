package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	removeisstrackers "naokiagents/service/core/application/usecases/projects/trackers/remove"
)

func (h *Handler) RemoveIssTrackers(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req RemoveIssTrackersRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	for _, t := range req.IssTrackers {
		adapter, dashboardID := parseIsstrackerRef(t.Ref)
		_, err := h.removeTrackers.Execute(r.Context(), removeisstrackers.Command{
			AccountID:   h.accountID(r),
			ProjectName: name,
			Adapter:     adapter,
			DashboardID: dashboardID,
		})
		if err != nil {
			httputil.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	w.WriteHeader(http.StatusNoContent)
}
