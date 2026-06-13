package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	deleteticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/delete"
)

func (h *Handler) DeleteTicket(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByTicket(r, r.PathValue("ticketId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "ticket not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "delete") {
		return
	}
	id := r.PathValue("ticketId")

	if _, err := h.deleteTicket.Execute(r.Context(), deleteticket.Command{
		OrganizationID: h.organizationID(r),
		TicketID:       id,
	}); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
