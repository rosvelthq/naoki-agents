package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	createmessage "naokiagents/service/core/application/usecases/tickets/resources/messages/create"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) CreateMessage(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByThread(r, r.PathValue("threadId"))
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

	uc := di.Resolve[*createmessage.UseCase](scope)
	id := r.PathValue("threadId")

	var req CreateMessageRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Message == "" {
		httputil.WriteError(w, http.StatusBadRequest, "message is required")
		return
	}

	resp, err := uc.Execute(r.Context(), createmessage.Command{
		AccountID: h.accountID(r),
		ThreadID:  id,
		Message:   req.Message,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, IDResponse{ID: resp.ID})
}
