package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	removerelation "naokiagents/service/core/application/usecases/tickets/resources/relations/remove"
)

func (h *Handler) RemoveRelation(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByTicket(r, r.PathValue("ticketId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "ticket not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "update") {
		return
	}
	relationID := r.PathValue("relationId")

	if _, err := h.removeRelation.Execute(r.Context(), removerelation.Command{
		AccountID:  h.accountID(r),
		RelationID: relationID,
	}); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
