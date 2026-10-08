package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	createpin "naokiagents/service/core/application/usecases/tickets/resources/commentpins/create"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) CreateCommentPin(w http.ResponseWriter, r *http.Request) {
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

	var req CreateCommentPinRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Selector == "" {
		httputil.WriteError(w, http.StatusBadRequest, "selector is required")
		return
	}
	if req.Message == "" {
		httputil.WriteError(w, http.StatusBadRequest, "message is required")
		return
	}

	uc := di.MustGet[*createpin.UseCase](scope)
	resp, err := uc.Execute(r.Context(), createpin.Command{
		AccountID:    h.accountID(r),
		TicketID:     r.PathValue("ticketId"),
		Route:        req.Route,
		Endpoint:     req.Endpoint,
		Context:      req.Context,
		Selector:     req.Selector,
		Label:        req.Label,
		AnchorX:      req.AnchorX,
		AnchorY:      req.AnchorY,
		PageX:        req.PageX,
		PageY:        req.PageY,
		FirstMessage: req.Message,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, IDResponse{ID: resp.ID})
}
