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

type restoreRequest struct {
	TurnID string `json:"turnId"`
}

// Restore serves POST /v2/threads/{threadId}/restore. It forks a session chat
// immediately after a finished turn and restores that turn's code checkpoint.
// Restoring the latest finished turn still forks, even if its code is already
// the workspace's current tree.
func (h *Handler) Restore(w http.ResponseWriter, r *http.Request) {
	h.logRequest(r, "POST /v2/threads/{threadId}/restore")
	thread, ok := h.authorizeWrite(w, r)
	if !ok {
		return
	}
	if thread.Type != conversations.ThreadChat || thread.TicketID == nil {
		threadNotFound(w)
		return
	}
	var req restoreRequest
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
	uc, err := di.Get[*rewindsession.UseCase](scope)
	if err != nil {
		internalError(w, "resolve session restore", err)
		return
	}
	resp, err := uc.Restore(r.Context(), rewindsession.RestoreCommand{
		AccountID: accountID, TicketID: *thread.TicketID, ThreadID: thread.ID, TurnID: req.TurnID,
	})
	if err != nil {
		writeRestoreError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, rewindResponse(resp))
}

func writeRestoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, conversations.ErrNotFound), errors.Is(err, ticket.ErrNotFound):
		httputil.WriteError(w, http.StatusNotFound, "turn not found")
	case errors.Is(err, ticket.ErrBusy), errors.Is(err, ticket.ErrSessionAwaitingUser):
		httputil.WriteError(w, http.StatusConflict, "busy")
	case errors.Is(err, rewindsession.ErrTurnNotFinished), errors.Is(err, rewindsession.ErrTurnNotInLineage),
		errors.Is(err, ticket.ErrInvalidSession), errors.Is(err, conversations.ErrInvalid):
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	default:
		internalError(w, "restore session", err)
	}
}
