package agentic

import (
	"errors"
	"net/http"
	"strings"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	sendagentic "naokiagents/service/core/application/usecases/tickets/capabilities/agentic/send"
	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/infrastructure/di"
)

type SendRequest struct {
	Message         string   `json:"message"`
	AttachmentIDs   []string `json:"attachmentIds,omitempty"`
	ParentMessageID *string  `json:"parentMessageId,omitempty"`
	Model           string   `json:"model,omitempty"`
}

type SendResponse struct {
	UserMessageID string `json:"userMessageId"`
	AgentID       string `json:"agentId"`
	AgentName     string `json:"agentName"`
}

// Send accepts a mention message on a ticket thread and starts the agentic
// turn. The turn runs async server-side; replies arrive on the thread via
// realtime broadcast, so the response is 202 Accepted.
func (h *Handler) Send(w http.ResponseWriter, r *http.Request) {
	threadID := r.PathValue("threadId")
	projectID, err := h.projectIDByThread(r, threadID)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "thread not found")
		return
	}
	// Posting a mention writes to the thread; same project gate as message create.
	if h.forbid(w, r, projectID, "tickets", "update") {
		return
	}

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	var req SendRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Message) == "" {
		httputil.WriteError(w, http.StatusBadRequest, "message required")
		return
	}

	stream := strings.Contains(r.Header.Get("Accept"), "text/event-stream")
	uc := di.MustGet[*sendagentic.UseCase](scope)
	resp, err := uc.Execute(r.Context(), sendagentic.Command{
		AccountID:       h.accountID(r),
		ThreadID:        threadID,
		Content:         req.Message,
		AttachmentIDs:   req.AttachmentIDs,
		ParentMessageID: req.ParentMessageID,
		Model:           req.Model,
		Stream:          stream,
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

	httputil.WriteJSON(w, http.StatusAccepted, SendResponse{
		UserMessageID: resp.UserMessageID,
		AgentID:       resp.AgentID,
		AgentName:     resp.AgentName,
	})
}

func writeSendError(w http.ResponseWriter, err error) {
	if usecasehttperr.WriteModelPolicyError(w, err) || usecasehttperr.WriteBillingLimitError(w, err) || usecasehttperr.WriteMonthlyLLMLimitError(w, err) {
		return
	}
	switch {
	case errors.Is(err, ticket.ErrParentMessageNotFound):
		httputil.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ticket.ErrAgenticBusy):
		httputil.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ticket.ErrAgenticAwaitingUser):
		httputil.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ticket.ErrNoPendingAskUser):
		httputil.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ticket.ErrNoAgentMention),
		errors.Is(err, ticket.ErrMentionedAgentNotFound),
		errors.Is(err, ticket.ErrMentionedAgentAmbiguous),
		errors.Is(err, ticket.ErrAgenticNotStandard),
		errors.Is(err, ticket.ErrNestedReply),
		errors.Is(err, ticket.ErrParentThreadMismatch),
		errors.Is(err, ticket.ErrInvalidAgenticSend):
		httputil.WriteError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
	}
}
