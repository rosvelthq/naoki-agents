package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	addlabel "naokiagents/service/core/application/usecases/tickets/resources/labels/add"
	"naokiagents/service/infrastructure/di"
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

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*addlabel.UseCase](scope)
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

	if _, err := uc.Execute(r.Context(), addlabel.Command{
		TicketID: id,
		Label:    req.Label,
	}); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
