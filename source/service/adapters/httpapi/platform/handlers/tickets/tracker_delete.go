package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	deletetracker "naokiagents/service/core/application/usecases/tickets/trackers/delete"
)

func (h *Handler) DeleteTracker(w http.ResponseWriter, r *http.Request) {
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
