package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	gettracker "naokiagents/service/core/application/usecases/tickets/resources/trackers/get"
)

func (h *Handler) GetTracker(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByTracker(r, r.PathValue("ticketTrackerId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "tracker not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "read") {
		return
	}
	trackerID := r.PathValue("ticketTrackerId")

	resp, err := h.getTracker.Execute(r.Context(), gettracker.Command{
		OrganizationID: h.organizationID(r),
		TrackerID:      trackerID,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, TrackerDTO{
		ID:          resp.ID,
		Name:        resp.Name,
		Alias:       resp.Alias,
		Integration: resp.Integration,
	})
}
