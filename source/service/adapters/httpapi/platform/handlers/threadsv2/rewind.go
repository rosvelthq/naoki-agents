package threadsv2

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	rewindsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/rewind"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/infrastructure/di"
	"naokiagents/services/conversations"
)

type rewindRequest struct {
	MessageID string `json:"messageId"`
}

// RewindResponse is the answer to an "undo to here" (forks S2).
type RewindResponse struct {
	// ThreadID is the new thread, already the session's conversation.
	ThreadID           string `json:"threadId"`
	ForkedFromThreadID string `json:"forkedFromThreadId"`
	ForkedAtPosition   int64  `json:"forkedAtPosition"`
	CodeRestored       bool   `json:"codeRestored"`
	// RestoredSHA is the commit whose files the branch got back; null when
	// the code was not restored.
	RestoredSHA *string `json:"restoredSha"`
	// CodeNote says why the code was not restored (or what is pending).
	CodeNote string `json:"codeNote"`
	// DraftText is the undone message's text, for the composer.
	DraftText string `json:"draftText"`
}

// Rewind serves POST /v2/threads/{threadId}/rewind: undo the session back to
// before one of the caller's messages. Only a CHAT thread that is a session's
// current conversation can be rewound, with the permission sending in it
// takes.
func (h *Handler) Rewind(w http.ResponseWriter, r *http.Request) {
	h.logRequest(r, "POST /v2/threads/{threadId}/rewind")
	thread, ok := h.authorizeWrite(w, r)
	if !ok {
		return
	}
	if thread.Type != conversations.ThreadChat || thread.TicketID == nil {
		threadNotFound(w)
		return
	}
	var req rewindRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if !isUUID(req.MessageID) {
		httputil.WriteError(w, http.StatusNotFound, "message not found")
		return
	}
	accountID, scope, ok := writeContext(w, r)
	if !ok {
		return
	}
	uc, err := di.Get[*rewindsession.UseCase](scope)
	if err != nil {
		internalError(w, "resolve session rewind", err)
		return
	}
	resp, err := uc.Execute(r.Context(), rewindsession.Command{
		AccountID: accountID, TicketID: *thread.TicketID, ThreadID: thread.ID, MessageID: req.MessageID,
	})
	if err != nil {
		writeRewindError(w, err)
		return
	}
	out := rewindResponse(resp)
	httputil.WriteJSON(w, http.StatusOK, out)
}

func rewindResponse(resp rewindsession.Response) RewindResponse {
	out := RewindResponse{
		ThreadID: resp.ThreadID, ForkedFromThreadID: resp.ForkedFromThreadID, ForkedAtPosition: resp.ForkedAtPosition,
		CodeRestored: resp.CodeRestored, CodeNote: resp.CodeNote, DraftText: resp.DraftText,
	}
	if resp.CodeRestored && resp.RestoredSHA != "" {
		sha := resp.RestoredSHA
		out.RestoredSHA = &sha
	}
	return out
}

// writeRewindError maps a rewind's refusals onto the contract: 404 when the
// thread or message is not the caller's in this session, 409 {"error":"busy"}
// while anything is running or waiting, 422 for a message that is not a user
// message (or a closed session).
func writeRewindError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, conversations.ErrNotFound), errors.Is(err, ticket.ErrNotFound):
		httputil.WriteError(w, http.StatusNotFound, "message not found")
	case errors.Is(err, ticket.ErrBusy), errors.Is(err, ticket.ErrSessionAwaitingUser):
		httputil.WriteError(w, http.StatusConflict, "busy")
	case errors.Is(err, ticket.ErrNotUserMessage), errors.Is(err, ticket.ErrInvalidSession),
		errors.Is(err, conversations.ErrInvalid):
		httputil.WriteError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		internalError(w, "rewind session", err)
	}
}
