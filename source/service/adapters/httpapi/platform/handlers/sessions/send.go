package sessions

import (
	"net/http"
	"strings"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	sendsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/send"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) SendMessage(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*sendsession.UseCase](scope)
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

	resp, err := uc.Execute(r.Context(), sendsession.Command{
		AccountID:     accountID,
		TicketID:      r.PathValue("ticketId"),
		Content:       req.Content,
		AttachmentIDs: req.AttachmentIDs,
		Model:         req.Model,
	})
	if err != nil {
		writeSessionError(w, err)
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
