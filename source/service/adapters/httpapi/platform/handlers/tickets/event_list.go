package tickets

import (
	"encoding/json"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	listevents "naokiagents/service/core/application/usecases/tickets/resources/events/list"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListEvents(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByTicket(r, r.PathValue("ticketId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "ticket not found")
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

	org := di.MustGet[input.CurrentOrganization](scope)
	uc := di.MustGet[*listevents.UseCase](scope)
	id := r.PathValue("ticketId")
	offset, limit := httputil.PaginationFromRequest(r)

	resp, err := uc.Execute(r.Context(), listevents.Command{
		TicketID: id,
		Offset:   offset,
		Limit:    limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	items := make([]TicketEventDTO, len(resp.Items))
	for i, ev := range resp.Items {
		dto := TicketEventDTO{
			ID:             ev.ID,
			OrganizationID: org.ID(),
			TicketID:       ev.TicketID,
			Kind:           ev.Kind,
			Status:         ev.Status,
			Payload:        ev.Payload,
			CreatedAt:      ev.CreatedAt,
		}
		if ev.JobID != "" {
			jobID := ev.JobID
			dto.JobID = &jobID
		}
		if len(dto.Payload) == 0 {
			dto.Payload = json.RawMessage("{}")
		}
		items[i] = dto
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[TicketEventDTO]{
		Offset: offset,
		Limit:  limit,
		Total:  resp.Total,
		Items:  items,
	})
}
