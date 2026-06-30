package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	gettracker "naokiagents/service/core/application/usecases/tickets/resources/trackers/get"
	"naokiagents/service/infrastructure/di"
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

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*gettracker.UseCase](scope)
	trackerID := r.PathValue("ticketTrackerId")

	resp, err := uc.Execute(r.Context(), gettracker.Command{
		TrackerID: trackerID,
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
