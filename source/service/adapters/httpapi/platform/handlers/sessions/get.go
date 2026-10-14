package sessions

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	getsession "naokiagents/service/core/application/usecases/tickets/resources/sessions/get"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) GetSession(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*getsession.UseCase](scope)
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	resp, err := uc.Execute(r.Context(), getsession.Command{
		AccountID: accountID,
		TicketID:  r.PathValue("ticketId"),
	})
	if err != nil {
		writeSessionError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, SessionDTO{
		ID:             resp.ID,
		Name:           resp.Name,
		Description:    resp.Description,
		Status:         resp.Status,
		Substatus:      resp.Substatus,
		Kind:           "INTERACTIVE",
		ChatThreadID:   resp.ChatThreadID,
		TurnCount:      resp.TurnCount,
		SendInProgress: resp.SendInProgress,
		ForkedFrom: func() *SessionForkedFromDTO {
			if resp.ForkedFrom == nil {
				return nil
			}
			return forkedFromDTO(resp.ForkedFrom.TicketID, resp.ForkedFrom.Name, resp.ForkedFrom.TurnID)
		}(),
		Origin:    originDTO(resp.Origin),
		CreatedAt: resp.CreatedAt,
		UpdatedAt: resp.UpdatedAt,
	})
}
