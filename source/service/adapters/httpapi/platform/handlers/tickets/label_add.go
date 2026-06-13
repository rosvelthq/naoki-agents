package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	addlabel "naokiagents/service/core/application/usecases/tickets/resources/labels/add"
)

func (h *Handler) AddLabel(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByTicket(r, r.PathValue("ticketId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "ticket not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "update") {
		return
	}
	id := r.PathValue("ticketId")

	var req AddLabelRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Label == "" {
		httputil.WriteError(w, http.StatusBadRequest, "label is required")
		return
	}

	if _, err := h.addLabel.Execute(r.Context(), addlabel.Command{
		OrganizationID: h.organizationID(r),
		TicketID:       id,
		Label:          req.Label,
	}); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
