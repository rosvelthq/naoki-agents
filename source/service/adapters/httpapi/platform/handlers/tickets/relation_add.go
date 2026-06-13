package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	addrelation "naokiagents/service/core/application/usecases/tickets/resources/relations/add"
)

func (h *Handler) AddRelation(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByTicket(r, r.PathValue("ticketId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "ticket not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "update") {
		return
	}
	id := r.PathValue("ticketId")

	var req AddRelationRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ToTicketID == "" || req.Type == "" {
		httputil.WriteError(w, http.StatusBadRequest, "toTicketId and type are required")
		return
	}

	resp, err := h.addRelation.Execute(r.Context(), addrelation.Command{
		OrganizationID: h.organizationID(r),
		FromTicketID:   id,
		ToTicketID:     req.ToTicketID,
		Type:           req.Type,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, IDResponse{ID: resp.ID})
}
