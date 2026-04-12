package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listthreads "naokiagents/service/core/application/usecases/tickets/threads/list"
)

func (h *Handler) ListThreads(w http.ResponseWriter, r *http.Request) {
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
