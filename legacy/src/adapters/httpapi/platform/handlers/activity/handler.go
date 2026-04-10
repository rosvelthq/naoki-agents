package activity

import (
	"net/http"
	"strconv"
	"time"

	"naokiagents/adapters/httpapi/platform/internal/httputil"
	"naokiagents/core/ports/output"
)

// Config carries the dependencies the activity handler needs.
type Config struct {
	EventStore output.IssueEventStore
}

// Handler implements activity-scoped HTTP endpoints.
type Handler struct {
	eventStore output.IssueEventStore
}

// NewHandler creates a Handler from the given configuration.
func NewHandler(cfg Config) *Handler {
	return &Handler{eventStore: cfg.EventStore}
}

// ---------------------------------------------------------------------------
// GET /projects/{id}/activity
// ---------------------------------------------------------------------------

func (h *Handler) ListByProject(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	q := r.URL.Query()

	opts := output.EventQueryOptions{}

	if v := q.Get("event_type"); v != "" {
		opts.EventType = &v
	}
	if v := q.Get("since"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			opts.Since = &t
		}
	}
	if v := q.Get("limit"); v != "" {
		opts.Limit, _ = strconv.Atoi(v)
	}

	events, err := h.eventStore.ListByProject(r.Context(), projectID, opts)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	items := make([]EventResponse, 0, len(events))
	for _, evt := range events {
		items = append(items, EventResponse{
			ID:        evt.ID,
			IssueID:   evt.IssueID,
			ProjectID: evt.ProjectID,
			EventType: evt.EventType,
			Payload:   evt.Payload,
			CreatedAt: evt.CreatedAt.Format(time.RFC3339),
		})
	}

	httputil.WriteJSON(w, http.StatusOK, ListEventsResponse{Events: items})
}
