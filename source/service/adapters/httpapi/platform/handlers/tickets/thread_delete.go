package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	deletethread "naokiagents/service/core/application/usecases/tickets/resources/threads/delete"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) DeleteThread(w http.ResponseWriter, r *http.Request) {
	threadID := r.PathValue("threadId")
	projectID, err := h.projectIDByThread(r, threadID)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "thread not found")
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

	uc := di.MustGet[*deletethread.UseCase](scope)
	if _, err := uc.Execute(r.Context(), deletethread.Command{ThreadID: threadID}); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
