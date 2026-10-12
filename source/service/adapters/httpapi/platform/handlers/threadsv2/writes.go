package threadsv2

import (
	"errors"
	"net/http"
	"strings"

	agenticstream "naokiagents/service/adapters/httpapi/platform/handlers/agentic"
	chatstream "naokiagents/service/adapters/httpapi/platform/handlers/chat"
	sessionstream "naokiagents/service/adapters/httpapi/platform/handlers/sessions"
	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/messageid"
	"naokiagents/service/core/application/library/threadprompt"
	"naokiagents/service/core/application/library/threadturn"
	sendchat "naokiagents/service/core/application/usecases/chat/capabilities/messages/send"
	answeragentic "naokiagents/service/core/application/usecases/tickets/capabilities/agentic/answer"
	sendagentic "naokiagents/service/core/application/usecases/tickets/capabilities/agentic/send"
	answersession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/answer"
	interruptsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/interrupt"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	sendsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/send"
	createmessage "naokiagents/service/core/application/usecases/tickets/resources/messages/create"
	"naokiagents/service/core/domain/chat"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/infrastructure/di"
	"naokiagents/services/conversations"
)

type sendRequest struct {
	ClientMessageID string   `json:"clientMessageId"`
	Text            string   `json:"text"`
	AttachmentIDs   []string `json:"attachmentIds,omitempty"`
	Mentions        []string `json:"mentions,omitempty"`
	Model           string   `json:"model,omitempty"`
	Mode            *string  `json:"mode,omitempty"`
}

type answerRequest struct {
	CallID string `json:"callId"`
	Answer string `json:"answer"`
	Model  string `json:"model,omitempty"`
}

type acceptedResponse struct {
	MessageID string `json:"messageId"`
	TurnID    string `json:"turnId"`
}

func (h *Handler) SendMessage(w http.ResponseWriter, r *http.Request) {
	h.logRequest(r, "POST /v2/threads/{threadId}/messages")
	thread, ok := h.authorizeWrite(w, r)
	if !ok {
		return
	}
	var req sendRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if !isUUID(req.ClientMessageID) {
		httputil.WriteError(w, http.StatusBadRequest, "clientMessageId must be a UUID")
		return
	}
	if req.Mode != nil && !threadprompt.KnownMode(*req.Mode) {
		httputil.WriteError(w, http.StatusUnprocessableEntity, "unknown mode")
		return
	}
	wantSSE := strings.Contains(r.Header.Get("Accept"), "text/event-stream")
	// The assistant's turn is cancelled when its stream closes: it has no
	// detached mode. Refuse before anything is written.
	if thread.Type == conversations.ThreadAssistant && !wantSSE {
		httputil.WriteError(w, http.StatusBadRequest, "Accept: text/event-stream required")
		return
	}
	accountID, scope, ok := writeContext(w, r)
	if !ok {
		return
	}
	// A retry of a message the server already has must not run its turn again.
	if prior, found, err := h.priorSend(r, thread, req.ClientMessageID); err != nil {
		writeMutationError(w, err)
		return
	} else if found {
		httputil.WriteJSON(w, http.StatusOK, prior)
		return
	}
	if req.Mode != nil {
		if err := h.changeMode(r, thread, *req.Mode); err != nil {
			writeMutationError(w, err)
			return
		}
	}
	switch thread.Type {
	case conversations.ThreadAssistant:
		uc, err := di.Get[*sendchat.UseCase](scope)
		if err != nil {
			internalError(w, "resolve chat send", err)
			return
		}
		resp, err := uc.Execute(r.Context(), sendchat.Command{
			AccountID: accountID, ConversationID: thread.ID, ClientMessageID: req.ClientMessageID,
			Content: req.Text, AttachmentIDs: req.AttachmentIDs, Model: req.Model,
		})
		if err != nil {
			writeMutationError(w, err)
			return
		}
		if err := chatstream.WriteEventStream(w, resp.Events); err != nil {
			return
		}
	case conversations.ThreadChat:
		uc, err := di.Get[*sendsession.UseCase](scope)
		if err != nil || thread.TicketID == nil {
			internalError(w, "resolve session send", err)
			return
		}
		resp, err := uc.Execute(r.Context(), sendsession.Command{
			AccountID: accountID, TicketID: *thread.TicketID, ClientMessageID: req.ClientMessageID,
			Content: req.Text, AttachmentIDs: req.AttachmentIDs, Model: req.Model,
		})
		if err != nil {
			writeMutationError(w, err)
			return
		}
		if wantSSE {
			_ = sessionstream.WriteEventStream(w, resp.Events)
			return
		}
		go sessionlib.Drain(resp.Events)
		httputil.WriteJSON(w, http.StatusAccepted, acceptedResponse{MessageID: resp.MessageID, TurnID: resp.TurnID})
	case conversations.ThreadDiscussion:
		uc, err := di.Get[*sendagentic.UseCase](scope)
		if err != nil {
			internalError(w, "resolve agentic send", err)
			return
		}
		resp, err := uc.Execute(r.Context(), sendagentic.Command{
			AccountID: accountID, ThreadID: thread.ID, ClientMessageID: req.ClientMessageID,
			Content: req.Text, AttachmentIDs: req.AttachmentIDs, Model: req.Model, Stream: wantSSE,
		})
		if err != nil {
			writeMutationError(w, err)
			return
		}
		if wantSSE {
			_ = agenticstream.WriteEventStream(w, resp.Events)
			return
		}
		httputil.WriteJSON(w, http.StatusAccepted, acceptedResponse{MessageID: resp.UserMessageID, TurnID: resp.TurnID})
	case conversations.ThreadSystem:
		uc, err := di.Get[*createmessage.UseCase](scope)
		if err != nil {
			internalError(w, "resolve message create", err)
			return
		}
		resp, err := uc.Execute(r.Context(), createmessage.Command{
			AccountID: accountID, ThreadID: thread.ID, ClientMessageID: req.ClientMessageID,
			Message: req.Text, AttachmentIDs: req.AttachmentIDs,
		})
		if err != nil {
			writeMutationError(w, err)
			return
		}
		httputil.WriteJSON(w, http.StatusAccepted, acceptedResponse{MessageID: resp.ID, TurnID: resp.ID})
	}
}

func (h *Handler) Answer(w http.ResponseWriter, r *http.Request) {
	h.logRequest(r, "POST /v2/threads/{threadId}/messages/{messageId}/answer")
	thread, ok := h.authorizeWrite(w, r)
	if !ok {
		return
	}
	var req answerRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if strings.TrimSpace(req.CallID) == "" || strings.TrimSpace(req.Answer) == "" {
		httputil.WriteError(w, http.StatusBadRequest, "callId and answer are required")
		return
	}
	messageID := r.PathValue("messageId")
	if !isUUID(messageID) {
		threadNotFound(w)
		return
	}
	if err := h.validateAsk(r, thread, messageID, req.CallID); err != nil {
		writeMutationError(w, err)
		return
	}
	accountID, scope, ok := writeContext(w, r)
	if !ok {
		return
	}
	wantSSE := strings.Contains(r.Header.Get("Accept"), "text/event-stream")

	switch thread.Type {
	case conversations.ThreadAssistant:
		if !wantSSE {
			httputil.WriteError(w, http.StatusBadRequest, "Accept: text/event-stream required")
			return
		}
		clientID, err := messageid.New()
		if err != nil {
			internalError(w, "generate answer message id", err)
			return
		}
		uc, err := di.Get[*sendchat.UseCase](scope)
		if err != nil {
			internalError(w, "resolve chat send", err)
			return
		}
		resp, err := uc.Execute(r.Context(), sendchat.Command{
			AccountID: accountID, ConversationID: thread.ID, ClientMessageID: clientID, Content: req.Answer, Model: req.Model,
		})
		if err != nil {
			writeMutationError(w, err)
			return
		}
		_ = chatstream.WriteEventStream(w, resp.Events)
	case conversations.ThreadChat:
		uc, err := di.Get[*answersession.UseCase](scope)
		if err != nil || thread.TicketID == nil {
			internalError(w, "resolve session answer", err)
			return
		}
		resp, err := uc.Execute(r.Context(), answersession.Command{
			AccountID: accountID, TicketID: *thread.TicketID, MessageID: messageID,
			ToolCallID: req.CallID, Content: req.Answer, Model: req.Model,
		})
		if err != nil {
			writeMutationError(w, err)
			return
		}
		if wantSSE {
			_ = sessionstream.WriteEventStream(w, resp.Events)
			return
		}
		go sessionlib.Drain(resp.Events)
		httputil.WriteJSON(w, http.StatusAccepted, acceptedResponse{MessageID: resp.MessageID, TurnID: resp.TurnID})
	case conversations.ThreadDiscussion:
		uc, err := di.Get[*answeragentic.UseCase](scope)
		if err != nil {
			internalError(w, "resolve agentic answer", err)
			return
		}
		resp, err := uc.Execute(r.Context(), answeragentic.Command{
			AccountID: accountID, ThreadID: thread.ID, MessageID: messageID,
			ToolCallID: req.CallID, Content: req.Answer, Model: req.Model, Stream: wantSSE,
		})
		if err != nil {
			writeMutationError(w, err)
			return
		}
		if wantSSE {
			_ = agenticstream.WriteEventStream(w, resp.Events)
			return
		}
		httputil.WriteJSON(w, http.StatusAccepted, acceptedResponse{MessageID: resp.ToolResultMessageID, TurnID: resp.TurnID})
	default:
		httputil.WriteError(w, http.StatusUnprocessableEntity, "thread does not support answers")
	}
}

func (h *Handler) Interrupt(w http.ResponseWriter, r *http.Request) {
	h.logRequest(r, "POST /v2/threads/{threadId}/interrupt")
	thread, ok := h.authorizeWrite(w, r)
	if !ok {
		return
	}
	accountID, scope, ok := writeContext(w, r)
	if !ok {
		return
	}
	if thread.Type == conversations.ThreadChat {
		uc, err := di.Get[*interruptsession.UseCase](scope)
		if err != nil || thread.TicketID == nil {
			internalError(w, "resolve session interrupt", err)
			return
		}
		if _, err := uc.Execute(r.Context(), interruptsession.Command{AccountID: accountID, TicketID: *thread.TicketID}); err != nil {
			writeMutationError(w, err)
			return
		}
	} else {
		if err := h.appendInterrupt(r, thread); err != nil {
			writeMutationError(w, err)
			return
		}
		if gate, err := di.Get[interfaces.TurngateService](scope); err == nil && gate != nil {
			gate.Interrupt(thread.ID)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// priorSend finds a message already stored under the client's id, with the
// turn it belongs to.
func (h *Handler) priorSend(r *http.Request, thread conversations.Thread, id string) (acceptedResponse, bool, error) {
	row, err := h.conv.GetMessage(r.Context(), conversations.GetMessage{
		OrganizationID: thread.OrganizationID, ThreadID: thread.ID, MessageID: id,
	})
	if errors.Is(err, conversations.ErrNotFound) {
		return acceptedResponse{}, false, nil
	}
	if err != nil {
		return acceptedResponse{}, false, err
	}
	turnID := row.ID
	if row.TurnID != nil && *row.TurnID != "" {
		turnID = *row.TurnID
	}
	return acceptedResponse{MessageID: row.ID, TurnID: turnID}, true, nil
}

// changeMode records a mode change as a thread event, only when it is one.
func (h *Handler) changeMode(r *http.Request, thread conversations.Thread, mode string) error {
	state, err := h.conv.ThreadState(r.Context(), conversations.GetThread{OrganizationID: thread.OrganizationID, ThreadID: thread.ID})
	if err != nil {
		return err
	}
	if state.Mode == mode || (state.Mode == "" && mode == threadprompt.ModeDefault) {
		return nil
	}
	payload, err := conversations.NewPayload(conversations.EventView{Kind: conversations.EventModeChanged, Mode: mode}, nil)
	if err != nil {
		return err
	}
	_, err = h.conv.Append(r.Context(), conversations.Append{
		OrganizationID: thread.OrganizationID, ThreadID: thread.ID,
		Messages: []conversations.NewMessage{{Type: conversations.TypeEvent, Payload: payload}},
	})
	return err
}

func (h *Handler) appendInterrupt(r *http.Request, thread conversations.Thread) error {
	_, err := threadturn.RequestInterrupt(r.Context(), h.conv, thread.OrganizationID, thread.ID)
	return err
}

func (h *Handler) validateAsk(r *http.Request, thread conversations.Thread, messageID, callID string) error {
	row, err := h.conv.GetMessage(r.Context(), conversations.GetMessage{
		OrganizationID: thread.OrganizationID, ThreadID: thread.ID, MessageID: messageID,
	})
	if err != nil {
		return err
	}
	if row.Type != conversations.TypeAssistant {
		return conversations.ErrInvalid
	}
	var view conversations.AssistantView
	if err := row.Payload.DecodeView(&view); err != nil {
		return conversations.ErrInvalid
	}
	for _, call := range view.Calls {
		if call.ID == callID && call.Interaction != nil {
			return nil
		}
	}
	return conversations.ErrNotFound
}

func writeContext(w http.ResponseWriter, r *http.Request) (string, *di.Scope, bool) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok || acct == nil || acct.ID == "" {
		httputil.WriteError(w, http.StatusUnauthorized, "auth required")
		return "", nil, false
	}
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return "", nil, false
	}
	return acct.ID, scope, true
}

func writeMutationError(w http.ResponseWriter, err error) {
	if usecasehttperr.WriteModelPolicyError(w, err) {
		return
	}
	switch {
	case errors.Is(err, conversations.ErrNotFound):
		httputil.WriteError(w, http.StatusNotFound, "message not found")
	case errors.Is(err, conversations.ErrInvalid), errors.Is(err, conversations.ErrNotEditable),
		errors.Is(err, ticket.ErrInvalidSession), errors.Is(err, ticket.ErrInvalidAgenticSend),
		errors.Is(err, chat.ErrInvalid):
		httputil.WriteError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, ticket.ErrBusy), errors.Is(err, ticket.ErrAgenticBusy),
		errors.Is(err, ticket.ErrSessionAwaitingUser), errors.Is(err, ticket.ErrAgenticAwaitingUser),
		errors.Is(err, ticket.ErrNoPendingAskUser), errors.Is(err, chat.ErrBusy):
		httputil.WriteError(w, http.StatusConflict, err.Error())
	default:
		internalError(w, "write thread", err)
	}
}
