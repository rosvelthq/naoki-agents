package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	deletetracker "naokiagents/service/core/application/usecases/tickets/resources/trackers/delete"
)

func (h *Handler) DeleteTracker(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByTracker(r, r.PathValue("ticketTrackerId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "tracker not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "delete") {
		return
	}
	trackerID := r.PathValue("ticketTrackerId")

	if _, err := h.deleteTracker.Execute(r.Context(), deletetracker.Command{
		OrganizationID: h.organizationID(r),
		TrackerID:      trackerID,
	}); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
