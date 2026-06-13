package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listmessages "naokiagents/service/core/application/usecases/tickets/resources/messages/list"
)

func (h *Handler) ListMessages(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("threadId")
	offset, limit := httputil.PaginationFromRequest(r)

	resp, err := h.listMessages.Execute(r.Context(), listmessages.Command{
		AccountID: h.accountID(r),
		ThreadID:  id,
		Offset:    offset,
		Limit:     limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	items := make([]MessageDTO, len(resp.Items))
	for i, m := range resp.Items {
		items[i] = MessageDTO{
			ID:        m.ID,
			Author:    m.Author,
			Message:   m.Message,
			CreatedAt: m.CreatedAt,
		}
	}
	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[MessageDTO]{
		Offset: offset,
		Limit:  limit,
		Total:  resp.Total,
		Items:  items,
	})
}
