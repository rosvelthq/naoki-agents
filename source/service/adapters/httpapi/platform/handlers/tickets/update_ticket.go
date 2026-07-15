package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	updateticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/update"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) UpdateTicket(w http.ResponseWriter, r *http.Request) {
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

	uc := di.MustGet[*updateticket.UseCase](scope)
	id := r.PathValue("ticketId")

	var req UpdateTicketRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := uc.Execute(r.Context(), updateticket.Command{
		TicketID:        id,
		Name:            req.Name,
		Description:     req.Description,
		Priority:        req.Priority,
		AssignedAgentID: req.AssignedAgentID,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "update ticket")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, ticketSummaryFromUpdate(resp))
}

func ticketSummaryFromUpdate(resp updateticket.Response) TicketSummaryDTO {
	return TicketSummaryDTO{
		ID:              resp.ID,
		Name:            resp.Name,
		Status:          resp.Status,
		Substatus:       resp.Substatus,
		Agentic:         AgenticString(resp.Agentic),
		Priority:        resp.Priority,
		Confidence:      resp.Confidence,
		Effort:          EffortString(resp.Effort),
		AssignedAgentID: resp.AssignedAgentID,
	}
}
