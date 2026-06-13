package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	removelabel "naokiagents/service/core/application/usecases/tickets/resources/labels/remove"
)

func (h *Handler) RemoveLabel(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByTicket(r, r.PathValue("ticketId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "ticket not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "update") {
		return
	}
	id := r.PathValue("ticketId")

	var req RemoveLabelRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Label == "" {
		httputil.WriteError(w, http.StatusBadRequest, "label is required")
		return
	}

	if _, err := h.removeLabel.Execute(r.Context(), removelabel.Command{
		OrganizationID: h.organizationID(r),
		TicketID:       id,
		Label:          req.Label,
	}); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
