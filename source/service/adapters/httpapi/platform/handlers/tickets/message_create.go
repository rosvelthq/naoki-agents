package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	createmessage "naokiagents/service/core/application/usecases/tickets/resources/messages/create"
)

func (h *Handler) CreateMessage(w http.ResponseWriter, r *http.Request) {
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

	resp, err := h.createMessage.Execute(r.Context(), createmessage.Command{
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
