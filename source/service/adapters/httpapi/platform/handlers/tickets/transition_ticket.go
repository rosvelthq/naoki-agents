package tickets

import (
	"log"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	domainticket "naokiagents/service/core/domain/ticket"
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
	resp, err := h.transitionTicket.Transition(r.Context(), orgID, id, domainticket.Status(req.Status))
	if err != nil {
		log.Printf("tickets transition: org_id=%s ticket_id=%s target_status=%q err=%v", orgID, id, req.Status, err)
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, TicketSummaryDTO{
		ID:         resp.ID,
		Name:       resp.Name,
		Status:     resp.Status,
		Priority:   resp.Priority,
		Confidence: resp.Confidence,
		Complexity: ComplexityString(resp.Complexity),
	})
}
