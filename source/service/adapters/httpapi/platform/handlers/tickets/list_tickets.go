package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	listtickets "naokiagents/service/core/application/usecases/tickets/resources/tickets/list"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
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

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	org := di.Resolve[input.CurrentOrganization](scope)
	uc := di.Resolve[*listtickets.UseCase](scope)
	trackerID := r.PathValue("ticketTrackerId")
	offset, limit := httputil.PaginationFromRequest(r)

	resp, err := uc.Execute(r.Context(), listtickets.Command{
		TrackerID: trackerID,
		Offset:    offset,
		Limit:     limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	items := make([]TicketSummaryDTO, len(resp.Items))
	for i, t := range resp.Items {
		items[i] = TicketSummaryDTO{
			ID:                t.ID,
			OrganizationID:    org.ID(),
			Name:              t.Name,
			Kind:              t.Kind,
			Status:            t.Status,
			Substatus:         t.Substatus,
			Agentic:           AgenticString(t.Agentic),
			Priority:          t.Priority,
			Confidence:        t.Confidence,
			Effort:            EffortString(t.Effort),
			AssignedAgentID:   t.AssignedAgentID,
			AssignedMemberIDs: t.AssignedMemberIDs,
		}
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[TicketSummaryDTO]{
		Offset: offset,
		Limit:  limit,
		Total:  resp.Total,
		Items:  items,
	})
}
