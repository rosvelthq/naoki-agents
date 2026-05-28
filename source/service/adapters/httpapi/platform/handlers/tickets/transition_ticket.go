package tickets

import (
	"errors"
	"log"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	domainticket "naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

func (h *Handler) TransitionTicket(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByTicket(r, r.PathValue("ticketId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "ticket not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "transition") {
		return
	}
	id := r.PathValue("ticketId")

	var req TransitionRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Status == "" {
		httputil.WriteError(w, http.StatusBadRequest, "status is required")
		return
	}

	orgID := h.organizationID(r)
	next := domainticket.Status(req.Status)
	resp, err := h.ticketMove.Move(r.Context(), orgID, id, domainticket.MoveCommand{
		Status:    next,
		Substatus: string(next),
		Actor:     domainticket.Actor{Kind: domainticket.ActorIdentity, Name: "transition"},
		Reason:    "transition",
	})
	if err != nil {
		log.Printf("tickets transition: org_id=%s ticket_id=%s target_status=%q err=%v", orgID, id, req.Status, err)
		switch {
		case errors.Is(err, ticketmove.ErrTicketNotFound):
			httputil.WriteError(w, http.StatusNotFound, "ticket not found")
		case errors.Is(err, ticketmove.ErrInvalidMove):
			httputil.WriteError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, output.ErrInfrastructure):
			httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
		default:
			httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
		}
		return
	}

	httputil.WriteJSON(w, http.StatusOK, TicketSummaryDTO{
		ID:         resp.ID,
		Name:       resp.Name,
		Status:     resp.Status,
		Substatus:  resp.Substatus,
		Agentic:    AgenticString(resp.Agentic),
		Priority:   resp.Priority,
		Confidence: resp.Confidence,
		Complexity: ComplexityString(resp.Complexity),
	})
}
