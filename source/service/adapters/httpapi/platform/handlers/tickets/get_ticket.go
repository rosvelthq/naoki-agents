package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	getticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/get"
	"naokiagents/service/infrastructure/di"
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

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*getticket.UseCase](scope)
	id := r.PathValue("ticketId")

	resp, err := uc.Execute(r.Context(), getticket.Command{
		TicketID: id,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, TicketDTO{
		ID:                resp.ID,
		Name:              resp.Name,
		Description:       resp.Description,
		Kind:              resp.Kind,
		Status:            resp.Status,
		Substatus:         resp.Substatus,
		Agentic:           AgenticString(resp.Agentic),
		Priority:          resp.Priority,
		Confidence:        resp.Confidence,
		Effort:            EffortString(resp.Effort),
		AssignedAgentID:   resp.AssignedAgentID,
		AssignedMemberIDs: nonNilIDs(resp.AssignedMemberIDs),
		DueDate:           resp.DueDate,
		ActiveValueTarget: resp.ActiveValueTarget,
		ActiveRunMode:     resp.ActiveRunMode,
		Origin:            OriginDTO(resp.Origin),
		CreatedAt:         resp.CreatedAt,
		UpdatedAt:         resp.UpdatedAt,
	})
}
