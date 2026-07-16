package sessions

import (
	"net/http"
	"strings"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	answersession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/answer"
	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/infrastructure/di"
)

type answerAskRequest struct {
	Answer     string `json:"answer"`
	ToolCallID string `json:"toolCallId,omitempty"`
	Model      string `json:"model,omitempty"`
}

// AnswerAsk records the user's reply as the pending naoki_ask_user tool_result
// and streams the resumed session turn (SSE).
func (h *Handler) AnswerAsk(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*answersession.UseCase](scope)
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	var req answerAskRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if strings.TrimSpace(req.Answer) == "" {
		httputil.WriteError(w, http.StatusBadRequest, "answer is required")
		return
	}
	if !strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		httputil.WriteError(w, http.StatusBadRequest, "Accept: text/event-stream required")
		return
	}

	resp, err := uc.Execute(r.Context(), answersession.Command{
		AccountID:  accountID,
		TicketID:   r.PathValue("ticketId"),
		ToolCallID: req.ToolCallID,
		Content:    req.Answer,
		Model:      req.Model,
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
