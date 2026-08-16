package tickets

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	createthread "naokiagents/service/core/application/usecases/tickets/resources/threads/create"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) CreateThread(w http.ResponseWriter, r *http.Request) {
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

	uc := di.MustGet[*createthread.UseCase](scope)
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

	resp, err := uc.Execute(r.Context(), createthread.Command{
		TicketID:        id,
		Type:            req.Type,
		Name:            req.Name,
		AssignedAgentID: req.AssignedAgentID,
		MemberIDs:       req.MemberIDs,
	})
	if err != nil {
		var reached *billing.ErrLimitReached
		if errors.As(err, &reached) {
			usecasehttperr.WriteUseCaseError(w, err, "create thread")
			return
		}
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, IDResponse{ID: resp.ID})
}
