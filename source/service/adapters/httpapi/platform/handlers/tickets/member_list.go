package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	listmembers "naokiagents/service/core/application/usecases/tickets/resources/members/list"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListMembers(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByTicket(r, r.PathValue("ticketId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "ticket not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "read") {
		return
	}

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*listmembers.UseCase](scope)

	resp, err := uc.Execute(r.Context(), listmembers.Command{
		TicketID: r.PathValue("ticketId"),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "list ticket members")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, ticketMembersDTO(resp.TicketID, resp.AccountIDs))
}
