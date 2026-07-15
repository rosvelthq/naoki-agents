package sessions

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	transitionsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/transition"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) Transition(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*transitionsession.UseCase](scope)
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	var req transitionRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	resp, err := uc.Execute(r.Context(), transitionsession.Command{
		AccountID: accountID,
		TicketID:  r.PathValue("ticketId"),
		Status:    req.Status,
	})
	if err != nil {
		writeSessionError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"id":        resp.ID,
		"status":    resp.Status,
		"subStatus": resp.Substatus,
	})
}
