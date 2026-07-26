package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	createpinmsg "naokiagents/service/core/application/usecases/tickets/resources/commentpinmessages/create"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) CreateCommentPinMessage(w http.ResponseWriter, r *http.Request) {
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

	var req CreateCommentPinMessageRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Text == "" {
		httputil.WriteError(w, http.StatusBadRequest, "text is required")
		return
	}

	uc := di.MustGet[*createpinmsg.UseCase](scope)
	resp, err := uc.Execute(r.Context(), createpinmsg.Command{
		AccountID: h.accountID(r),
		PinID:     pinID,
		Text:      req.Text,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, IDResponse{ID: resp.ID})
}
