package tickets

import (
	"errors"
	"log"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	domainticket "naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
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

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	org := di.MustGet[input.CurrentOrganization](scope)
	ticketMove := di.MustGet[ticketmove.TicketMoveService](scope)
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

	next := domainticket.Status(req.Status)
	resp, err := ticketMove.Move(r.Context(), id, domainticket.MoveCommand{
		Status:    next,
		Substatus: string(next),
		Actor:     domainticket.Actor{Kind: domainticket.ActorIdentity, Name: "transition"},
		Reason:    "transition",
		// A person can move a ticket anywhere; skip state-machine invariants
		// for human-driven transitions.
		AllowAnyTransition: true,
	})
	if err != nil {
		log.Printf("tickets transition: org_id=%s ticket_id=%s target_status=%q err=%v", org.ID(), id, req.Status, err)
		if usecasehttperr.WriteBillingLimitError(w, err) {
			return
		}
		switch {
		case errors.Is(err, ticketmove.ErrTicketNotFound):
			httputil.WriteError(w, http.StatusNotFound, "ticket not found")
		case errors.Is(err, ticketmove.ErrInvalidMove), errors.Is(err, domainticket.ErrPipelineNotAllowed):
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
		Effort:     EffortString(resp.Effort),
	})
}
