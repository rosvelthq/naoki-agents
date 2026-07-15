package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	unassignmember "naokiagents/service/core/application/usecases/tickets/resources/members/unassign"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) UnassignMember(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByTicket(r, r.PathValue("ticketId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "ticket not found")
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

	uc := di.MustGet[*unassignmember.UseCase](scope)

	resp, err := uc.Execute(r.Context(), unassignmember.Command{
		TicketID:  r.PathValue("ticketId"),
		AccountID: r.PathValue("accountId"),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "unassign ticket member")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, ticketMembersDTO(resp.TicketID, resp.AccountIDs))
}
