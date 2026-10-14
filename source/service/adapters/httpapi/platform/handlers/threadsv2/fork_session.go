package threadsv2

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	forksession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/fork"
	rewindsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/rewind"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/infrastructure/di"
	"naokiagents/services/conversations"
)

type forkSessionRequest struct {
	TurnID string `json:"turnId"`
}

type ForkSessionResponse struct {
	TicketID     string  `json:"ticketId"`
	ChatThreadID string  `json:"chatThreadId"`
	Name         string  `json:"name"`
	Branch       string  `json:"branch"`
	HeadSHA      *string `json:"headSha"`
}

func (h *Handler) ForkSession(w http.ResponseWriter, r *http.Request) {
	h.logRequest(r, "POST /v2/threads/{threadId}/fork-session")
	thread, ok := h.authorizeWrite(w, r)
	if !ok {
		return
	}
	if thread.Type != conversations.ThreadChat || thread.TicketID == nil {
		threadNotFound(w)
		return
	}
	var req forkSessionRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if !isUUID(req.TurnID) {
		httputil.WriteError(w, http.StatusNotFound, "turn not found")
		return
	}
	accountID, scope, ok := writeContext(w, r)
	if !ok {
		return
	}
	uc, err := di.Get[*forksession.UseCase](scope)
	if err != nil {
		internalError(w, "resolve session fork", err)
		return
	}
	resp, err := uc.Execute(r.Context(), forksession.Command{
		AccountID: accountID, TicketID: *thread.TicketID, ThreadID: thread.ID, TurnID: req.TurnID,
	})
	if err != nil {
		writeForkSessionError(w, err)
		return
	}
	out := ForkSessionResponse{
		TicketID: resp.TicketID, ChatThreadID: resp.ChatThreadID, Name: resp.Name, Branch: resp.Branch,
	}
	if resp.HeadSHA != "" {
		out.HeadSHA = &resp.HeadSHA
	}
	httputil.WriteJSON(w, http.StatusCreated, out)
}

func writeForkSessionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, conversations.ErrNotFound), errors.Is(err, conversations.ErrInvalid),
		errors.Is(err, ticket.ErrNotFound), errors.Is(err, ticket.ErrInvalidSession),
		errors.Is(err, rewindsession.ErrTurnNotFinished), errors.Is(err, rewindsession.ErrTurnNotInLineage):
		httputil.WriteError(w, http.StatusNotFound, "turn not found")
	case errors.Is(err, ticket.ErrBusy), errors.Is(err, ticket.ErrSessionAwaitingUser):
		httputil.WriteError(w, http.StatusConflict, "busy")
	default:
		internalError(w, "fork session", err)
	}
}
