package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	removerelation "naokiagents/service/core/application/usecases/tickets/resources/relations/remove"
	"naokiagents/service/infrastructure/di"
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

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*removerelation.UseCase](scope)
	relationID := r.PathValue("relationId")

	if _, err := uc.Execute(r.Context(), removerelation.Command{
		AccountID:  h.accountID(r),
		RelationID: relationID,
	}); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
