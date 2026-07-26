package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	deletepin "naokiagents/service/core/application/usecases/tickets/resources/commentpins/delete"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) DeleteCommentPin(w http.ResponseWriter, r *http.Request) {
	pinID := r.PathValue("pinId")
	projectID, err := h.projectIDByCommentPin(r, pinID)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "comment pin not found")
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

	uc := di.MustGet[*deletepin.UseCase](scope)
	if _, err := uc.Execute(r.Context(), deletepin.Command{PinID: pinID}); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
