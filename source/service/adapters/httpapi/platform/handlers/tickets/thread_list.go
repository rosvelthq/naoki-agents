package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	listthreads "naokiagents/service/core/application/usecases/tickets/resources/threads/list"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListThreads(w http.ResponseWriter, r *http.Request) {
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
	uc := di.MustGet[*listthreads.UseCase](scope)
	id := r.PathValue("ticketId")
	offset, limit := httputil.PaginationFromRequest(r)

	resp, err := uc.Execute(r.Context(), listthreads.Command{
		TicketID: id,
		Offset:   offset,
		Limit:    limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	items := make([]ThreadDTO, len(resp.Items))
	for i, t := range resp.Items {
		items[i] = ThreadDTO{
			ID:              t.ID,
			OrganizationID:  org.ID(),
			Type:            t.Type,
			Name:            t.Name,
			AssignedAgentID: t.AssignedAgentID,
			MemberIDs:       t.MemberIDs,
		}
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[ThreadDTO]{
		Offset: offset,
		Limit:  limit,
		Total:  resp.Total,
		Items:  items,
	})
}
