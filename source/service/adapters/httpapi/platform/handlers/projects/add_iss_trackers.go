package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	addisstrackers "naokiagents/service/core/application/usecases/projects/trackers/add"
)

func (h *Handler) AddIssTrackers(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req AddIssTrackersRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	trackers := make([]addisstrackers.TrackerRef, len(req.IssTrackers))
	for i, t := range req.IssTrackers {
		adapter, dashboardID := parseIsstrackerRef(t.Ref)
		trackers[i] = addisstrackers.TrackerRef{Adapter: adapter, DashboardID: dashboardID}
	}

	resp, err := h.addTrackers.Execute(r.Context(), addisstrackers.Command{
		AccountID:   h.accountID(r),
		ProjectName: name,
		Trackers:    trackers,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toTrackersResponse(resp))
}
