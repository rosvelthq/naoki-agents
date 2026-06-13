package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listtickets "naokiagents/service/core/application/usecases/tickets/resources/tickets/list"
)

func (h *Handler) ListTickets(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByTracker(r, r.PathValue("ticketTrackerId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "tracker not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "read") {
		return
	}
	trackerID := r.PathValue("ticketTrackerId")
	offset, limit := httputil.PaginationFromRequest(r)

	resp, err := h.listTickets.Execute(r.Context(), listtickets.Command{
		OrganizationID: h.organizationID(r),
		TrackerID:      trackerID,
		Offset:         offset,
		Limit:          limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	items := make([]TicketSummaryDTO, len(resp.Items))
	for i, t := range resp.Items {
		items[i] = TicketSummaryDTO{
			ID:              t.ID,
			Name:            t.Name,
			Status:          t.Status,
			Substatus:       t.Substatus,
			Agentic:         AgenticString(t.Agentic),
			Priority:        t.Priority,
			Confidence:      t.Confidence,
			Complexity:      ComplexityString(t.Complexity),
			AssignedAgentID: t.AssignedAgentID,
		}
	}
	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[TicketSummaryDTO]{
		Offset: offset,
		Limit:  limit,
		Total:  resp.Total,
		Items:  items,
	})
}
