package agentic

import (
	"net/http"
	"strings"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	answeragentic "naokiagents/service/core/application/usecases/tickets/capabilities/agentic/answer"
	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/infrastructure/di"
)

type AnswerRequest struct {
	Answer     string `json:"answer"`
	ToolCallID string `json:"toolCallId,omitempty"`
	Model      string `json:"model,omitempty"`
}

type AnswerResponse struct {
	ToolResultMessageID string `json:"toolResultMessageId"`
	AgentID             string `json:"agentId"`
	AgentName           string `json:"agentName"`
	ToolCallID          string `json:"toolCallId"`
}

// Answer records the user's reply as the pending naoki_ask_user tool_result
// and resumes the agentic turn (202 Accepted; replies via realtime).
func (h *Handler) Answer(w http.ResponseWriter, r *http.Request) {
	threadID := r.PathValue("threadId")
	projectID, err := h.projectIDByThread(r, threadID)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "thread not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "update") {
		return
	}

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	var req AnswerRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Answer == "" {
		httputil.WriteError(w, http.StatusBadRequest, "answer is required")
		return
	}

	stream := strings.Contains(r.Header.Get("Accept"), "text/event-stream")
	uc := di.MustGet[*answeragentic.UseCase](scope)
	resp, err := uc.Execute(r.Context(), answeragentic.Command{
		AccountID:  h.accountID(r),
		ThreadID:   threadID,
		ToolCallID: req.ToolCallID,
		Content:    req.Answer,
		Model:      req.Model,
		Stream:     stream,
	})
	if err != nil {
		writeSendError(w, err)
		return
	}

	if stream {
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
		return
	}

	httputil.WriteJSON(w, http.StatusAccepted, AnswerResponse{
		ToolResultMessageID: resp.ToolResultMessageID,
		AgentID:             resp.AgentID,
		AgentName:           resp.AgentName,
		ToolCallID:          resp.ToolCallID,
	})
}
