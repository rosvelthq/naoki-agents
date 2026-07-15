package chat

import (
	"net/http"
	"strconv"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	getmessage "naokiagents/service/core/application/usecases/chat/resources/messages/get"
	listmessages "naokiagents/service/core/application/usecases/chat/resources/messages/list"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListMessages(w http.ResponseWriter, r *http.Request) {
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	org := di.MustGet[input.CurrentOrganization](scope)
	uc := di.MustGet[*listmessages.UseCase](scope)
	conversationID := r.PathValue("id")
	cursor, _ := strconv.ParseInt(r.URL.Query().Get("cursor"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	resp, err := uc.Execute(r.Context(), listmessages.Command{
		AccountID:      accountID,
		ConversationID: conversationID,
		Cursor:         cursor,
		Limit:          limit,
	})
	if err != nil {
		writeChatError(w, err)
		return
	}

	items := make([]messageDTO, len(resp.Items))
	for i, msg := range resp.Items {
		items[i] = messageDTO{
			ID:             msg.ID,
			OrganizationID: org.ID(),
			Position:       msg.Position,
			Role:           string(msg.Role),
			AccountID:      msg.AccountID,
			Content:        msg.Content,
			CreatedAt:      msg.CreatedAt,
			Interrupted:    msg.Interrupted,
		}
	}

	httputil.WriteJSON(w, http.StatusOK, listMessagesResponse{Messages: items})
}

func (h *Handler) GetMessage(w http.ResponseWriter, r *http.Request) {
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	org := di.MustGet[input.CurrentOrganization](scope)
	uc := di.MustGet[*getmessage.UseCase](scope)
	conversationID := r.PathValue("id")
	resp, err := uc.Execute(r.Context(), getmessage.Command{
		AccountID:      accountID,
		ConversationID: conversationID,
		MessageID:      r.PathValue("mid"),
	})
	if err != nil {
		writeChatError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, messageDTO{
		ID:             resp.ID,
		OrganizationID: org.ID(),
		Position:       resp.Position,
		Role:           string(resp.Role),
		AccountID:      resp.AccountID,
		Content:        resp.Content,
		CreatedAt:      resp.CreatedAt,
		Interrupted:    resp.Interrupted,
	})
}
