package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
)

func (h *Handler) CreateTicket(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByTracker(r, r.PathValue("ticketTrackerId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "tracker not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "create") {
		return
	}
	trackerID := r.PathValue("ticketTrackerId")

	var req CreateTicketRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name == "" {
		httputil.WriteError(w, http.StatusBadRequest, "name is required")
		return
	}
	if req.Description == "" {
		httputil.WriteError(w, http.StatusBadRequest, "description is required")
		return
	}

	resp, err := h.createTicket.Execute(r.Context(), createticket.Command{
		AccountID:      h.accountID(r),
		OrganizationID: h.organizationID(r),
		TrackerID:      trackerID,
		Name:           req.Name,
		Description:    req.Description,
		Priority:       req.Priority,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, TicketSummaryDTO{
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
