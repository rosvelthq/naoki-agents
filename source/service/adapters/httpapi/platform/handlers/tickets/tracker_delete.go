package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	deletetracker "naokiagents/service/core/application/usecases/tickets/resources/trackers/delete"
	"naokiagents/service/infrastructure/di"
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

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*deletetracker.UseCase](scope)
	trackerID := r.PathValue("ticketTrackerId")

	if _, err := uc.Execute(r.Context(), deletetracker.Command{
		TrackerID: trackerID,
	}); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
