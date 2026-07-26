package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	updatepin "naokiagents/service/core/application/usecases/tickets/resources/commentpins/update"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) UpdateCommentPin(w http.ResponseWriter, r *http.Request) {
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

	var req UpdateCommentPinRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	uc := di.MustGet[*updatepin.UseCase](scope)
	if _, err := uc.Execute(r.Context(), updatepin.Command{PinID: pinID, Resolved: req.Resolved}); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
