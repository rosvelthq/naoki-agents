package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	listmessages "naokiagents/service/core/application/usecases/tickets/resources/messages/list"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListMessages(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByThread(r, r.PathValue("threadId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "thread not found")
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
	uc := di.MustGet[*listmessages.UseCase](scope)
	id := r.PathValue("threadId")
	offset, limit := httputil.PaginationFromRequest(r)

	resp, err := uc.Execute(r.Context(), listmessages.Command{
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
			ID:              m.ID,
			OrganizationID:  org.ID(),
			ParentMessageID: m.ParentMessageID,
			AgentID:         m.AgentID,
			Author:          m.Author,
			Message:         m.Message,
			CreatedAt:       m.CreatedAt,
		}
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[MessageDTO]{
		Offset: offset,
		Limit:  limit,
		Total:  resp.Total,
		Items:  items,
	})
}
