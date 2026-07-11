package sessions

import (
	"net/http"
	"strconv"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	getsession "naokiagents/service/core/application/usecases/tickets/resources/sessions/get"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListMessages(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	getUC := di.Resolve[*getsession.UseCase](scope)
	tickets := di.Resolve[output.TicketRepository](scope)
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	sess, err := getUC.Execute(r.Context(), getsession.Command{
		AccountID: accountID,
		TicketID:  r.PathValue("ticketId"),
	})
	if err != nil {
		writeSessionError(w, err)
		return
	}
	if sess.ChatThreadID == "" {
		httputil.WriteJSON(w, http.StatusOK, map[string]any{"items": []MessageDTO{}, "total": 0})
		return
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 200
	}
	rows, total, err := tickets.ListMessages(r.Context(), sess.ChatThreadID, offset, limit)
	if err != nil {
		writeSessionError(w, err)
		return
	}
	items := make([]MessageDTO, 0, len(rows))
	for _, m := range rows {
		items = append(items, MessageDTO{
			ID:        m.ID,
			Author:    string(m.Author),
			Message:   m.Message,
			CreatedAt: m.CreatedAt,
		})
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}
