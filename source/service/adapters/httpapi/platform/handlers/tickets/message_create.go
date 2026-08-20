package tickets

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	createmessage "naokiagents/service/core/application/usecases/tickets/resources/messages/create"
	"naokiagents/service/core/domain/ticket"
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

	uc := di.MustGet[*createmessage.UseCase](scope)
	id := r.PathValue("threadId")

	var req CreateMessageRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Message == "" && len(req.AttachmentIDs) == 0 {
		httputil.WriteError(w, http.StatusBadRequest, "message or attachments required")
		return
	}

	resp, err := uc.Execute(r.Context(), createmessage.Command{
		AccountID:       h.accountID(r),
		ThreadID:        id,
		Message:         req.Message,
		AttachmentIDs:   req.AttachmentIDs,
		ParentMessageID: req.ParentMessageID,
	})
	if err != nil {
		writeCreateMessageError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, IDResponse{ID: resp.ID})
}

func writeCreateMessageError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ticket.ErrParentMessageNotFound):
		httputil.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ticket.ErrNestedReply),
		errors.Is(err, ticket.ErrParentThreadMismatch),
		errors.Is(err, ticket.ErrRepliesNotAllowed),
		errors.Is(err, ticket.ErrHumanMessageNotAllowed):
		httputil.WriteError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, ticket.ErrAssistantThreadEndpoint):
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	default:
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	}
}
