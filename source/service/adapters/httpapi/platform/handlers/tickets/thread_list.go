package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listthreads "naokiagents/service/core/application/usecases/tickets/resources/threads/list"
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
	id := r.PathValue("ticketId")
	offset, limit := httputil.PaginationFromRequest(r)

	resp, err := h.listThreads.Execute(r.Context(), listthreads.Command{
		OrganizationID: h.organizationID(r),
		TicketID:       id,
		Offset:         offset,
		Limit:          limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	items := make([]ThreadDTO, len(resp.Items))
	for i, t := range resp.Items {
		items[i] = ThreadDTO{ID: t.ID, Type: t.Type}
	}
	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[ThreadDTO]{
		Offset: offset,
		Limit:  limit,
		Total:  resp.Total,
		Items:  items,
	})
}
