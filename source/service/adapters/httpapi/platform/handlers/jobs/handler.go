// Package jobs exposes endpoints over the unit-of-work queue. It
// lives here rather than in handlers/tickets because jobs are not inherently
// ticket-scoped (see flows.en.md) — tickets are just one caller of this
// endpoint today.
package jobs

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listbyticket "naokiagents/service/core/application/usecases/jobs/listbyticket"
	redrivejob "naokiagents/service/core/application/usecases/jobs/redrive"
)

// Handler owns the job endpoints.
type Handler struct {
	listByTicket *listbyticket.UseCase
	redrive      *redrivejob.UseCase
}

// NewHandler wires a fresh Handler. redriveUC may be nil when the job
// queue is not configured — the redrive route will respond 503.
func NewHandler(listByTicket *listbyticket.UseCase, redriveUC *redrivejob.UseCase) *Handler {
	return &Handler{listByTicket: listByTicket, redrive: redriveUC}
}

// Item is the per-row wire shape.
type Item struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Status      string `json:"status"`
	Attempt     int    `json:"attempt"`
	MaxAttempts int    `json:"maxAttempts"`
	Note        string `json:"note,omitempty"`
	CreatedAt   string `json:"createdAt"`
	StartedAt   string `json:"startedAt,omitempty"`
	FinishedAt  string `json:"finishedAt,omitempty"`
}

// Response is the top-level wire shape.
type Response struct {
	Items []Item `json:"items"`
}

// ListByTicket handles `GET /v1/jobs?ticket_id=<uuid>`.
func (h *Handler) ListByTicket(w http.ResponseWriter, r *http.Request) {
	ticketID := r.URL.Query().Get("ticket_id")
	if ticketID == "" {
		httputil.WriteError(w, http.StatusBadRequest, "ticket_id query parameter is required")
		return
	}
	orgID, _ := authctx.OrganizationIDFromContext(r.Context())
	resp, err := h.listByTicket.Execute(r.Context(), listbyticket.Command{
		OrganizationID: orgID,
		TicketID:       ticketID,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	out := Response{Items: make([]Item, len(resp.Items))}
	for i, it := range resp.Items {
		out.Items[i] = Item{
			ID:          it.ID,
			Kind:        it.Kind,
			Status:      it.Status,
			Attempt:     it.Attempt,
			MaxAttempts: it.MaxAttempts,
			Note:        it.Note,
			CreatedAt:   it.CreatedAt,
			StartedAt:   it.StartedAt,
			FinishedAt:  it.FinishedAt,
		}
	}
	httputil.WriteJSON(w, http.StatusOK, out)
}
