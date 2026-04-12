package tickets

import (
	"log"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	transitionticket "naokiagents/service/core/application/usecases/tickets/transition"
)

func (h *Handler) TransitionTicket(w http.ResponseWriter, r *http.Request) {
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
	resp, err := h.transitionTicket.Execute(r.Context(), transitionticket.Command{
		OrganizationID: orgID,
		TicketID:       id,
		Status:         req.Status,
	})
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
