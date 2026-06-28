package chat

import (
	"net/http"
	"strings"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	sendmessage "naokiagents/service/core/application/usecases/chat/capabilities/messages/send"
	sendlib "naokiagents/service/core/application/usecases/chat/capabilities/messages/send/library"
)

func (h *Handler) SendMessage(w http.ResponseWriter, r *http.Request) {
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	var req sendMessageRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if !strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		httputil.WriteError(w, http.StatusBadRequest, "Accept: text/event-stream required")
		return
	}

	resp, err := h.sendMessage.Execute(r.Context(), sendmessage.Command{
		OrganizationID: h.organizationID(r),
		AccountID:      accountID,
		ConversationID: r.PathValue("id"),
		Content:        req.Content,
		Model:          req.Model,
		Mode:           req.Mode,
	})
	if err != nil {
		writeChatError(w, err)
		return
	}

	flusher, err := beginSSE(w)
	if err != nil {
		sendlib.Drain(resp.Events)
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for ev := range resp.Events {
		if err := writeSSEFrame(w, flusher, ev); err != nil {
			return
		}
	}
}
