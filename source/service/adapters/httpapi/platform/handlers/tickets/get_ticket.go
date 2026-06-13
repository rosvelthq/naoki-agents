package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	getticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/get"
)

func (h *Handler) GetTicket(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByTicket(r, r.PathValue("ticketId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "ticket not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "read") {
		return
	}
	id := r.PathValue("ticketId")

	resp, err := h.getTicket.Execute(r.Context(), getticket.Command{
		OrganizationID: h.organizationID(r),
		TicketID:       id,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, TicketDTO{
		ID:              resp.ID,
		Name:            resp.Name,
		Description:     resp.Description,
		Status:          resp.Status,
		Substatus:       resp.Substatus,
		Agentic:         AgenticString(resp.Agentic),
		Priority:        resp.Priority,
		Confidence:      resp.Confidence,
		Complexity:      ComplexityString(resp.Complexity),
		AssignedAgentID: resp.AssignedAgentID,
		DueDate:         resp.DueDate,
		CreatedAt:       resp.CreatedAt,
		UpdatedAt:       resp.UpdatedAt,
	})
}
