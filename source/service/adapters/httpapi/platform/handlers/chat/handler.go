package chat

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	sendmessage "naokiagents/service/core/application/usecases/chat/capabilities/messages/send"
	archiveconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/archive"
	createconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/create"
	getconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/get"
	listconversations "naokiagents/service/core/application/usecases/chat/resources/conversations/list"
	updateconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/update"
	getmessage "naokiagents/service/core/application/usecases/chat/resources/messages/get"
	listmessages "naokiagents/service/core/application/usecases/chat/resources/messages/list"
)

type Handler struct {
	createConversation  *createconversation.UseCase
	getConversation     *getconversation.UseCase
	listConversations   *listconversations.UseCase
	updateConversation  *updateconversation.UseCase
	archiveConversation *archiveconversation.UseCase
	listMessages        *listmessages.UseCase
	getMessage          *getmessage.UseCase
	sendMessage         *sendmessage.UseCase
}

func NewHandler(
	createConversation *createconversation.UseCase,
	getConversation *getconversation.UseCase,
	listConversations *listconversations.UseCase,
	updateConversation *updateconversation.UseCase,
	archiveConversation *archiveconversation.UseCase,
	listMessages *listmessages.UseCase,
	getMessage *getmessage.UseCase,
	sendMessage *sendmessage.UseCase,
) *Handler {
	return &Handler{
		createConversation:  createConversation,
		getConversation:     getConversation,
		listConversations:   listConversations,
		updateConversation:  updateConversation,
		archiveConversation: archiveConversation,
		listMessages:        listMessages,
		getMessage:          getMessage,
		sendMessage:         sendMessage,
	}
}

func (h *Handler) organizationID(r *http.Request) string {
	id, _ := authctx.OrganizationIDFromContext(r.Context())
	return id
}

func (h *Handler) accountID(r *http.Request) (string, bool) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok || acct == nil || acct.ID == "" {
		return "", false
	}
	return acct.ID, true
}
