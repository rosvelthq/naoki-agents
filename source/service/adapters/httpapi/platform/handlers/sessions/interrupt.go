package sessions

import (
	"errors"
	"io"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	interruptsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/interrupt"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) Interrupt(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*interruptsession.UseCase](scope)
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	var req struct{}
	if err := httputil.DecodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	resp, err := uc.Execute(r.Context(), interruptsession.Command{
		AccountID: accountID,
		TicketID:  r.PathValue("ticketId"),
	})
	if err != nil {
		writeSessionError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"interrupted": resp.Interrupted,
		"leaseHeld":   resp.LeaseHeld,
	})
}
