package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	assignmember "naokiagents/service/core/application/usecases/tickets/resources/members/assign"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) AssignMember(w http.ResponseWriter, r *http.Request) {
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

	uc := di.MustGet[*assignmember.UseCase](scope)
	id := r.PathValue("ticketId")

	var req AssignMemberRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.AccountID == "" {
		httputil.WriteError(w, http.StatusBadRequest, "accountId is required")
		return
	}

	resp, err := uc.Execute(r.Context(), assignmember.Command{
		TicketID:  id,
		AccountID: req.AccountID,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "assign ticket member")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, ticketMembersDTO(resp.TicketID, resp.AccountIDs))
}

func ticketMembersDTO(ticketID string, accountIDs []string) TicketMembersDTO {
	if accountIDs == nil {
		accountIDs = []string{}
	}
	return TicketMembersDTO{TicketID: ticketID, AccountIDs: accountIDs}
}
