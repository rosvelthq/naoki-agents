package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	createthread "naokiagents/service/core/application/usecases/tickets/threads/create"
)

func (h *Handler) CreateThread(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("ticketId")

	var req CreateThreadRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Type == "" {
		httputil.WriteError(w, http.StatusBadRequest, "type is required")
		return
	}

	resp, err := h.createThread.Execute(r.Context(), createthread.Command{
		OrganizationID: h.organizationID(r),
		TicketID:       id,
		Type:           req.Type,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, IDResponse{ID: resp.ID})
}
