package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	removerelation "naokiagents/service/core/application/usecases/tickets/relations/remove"
)

func (h *Handler) RemoveRelation(w http.ResponseWriter, r *http.Request) {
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
