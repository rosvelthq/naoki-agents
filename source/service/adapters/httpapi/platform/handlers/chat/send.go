package chat

import (
	"net/http"
	"strings"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	sendmessage "naokiagents/service/core/application/usecases/chat/capabilities/messages/send"
	sendlib "naokiagents/service/core/application/usecases/chat/capabilities/messages/send/library"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) SendMessage(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*sendmessage.UseCase](scope)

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

	resp, err := uc.Execute(r.Context(), sendmessage.Command{
		AccountID:      accountID,
		ConversationID: r.PathValue("id"),
		Content:        req.Content,
		Model:          req.Model,
		Mode:           req.Mode,
		AttachmentIDs:  req.AttachmentIDs,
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
