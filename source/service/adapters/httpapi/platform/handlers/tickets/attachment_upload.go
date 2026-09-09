package tickets

import (
	"bytes"
	"errors"
	"io"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	uploadattachment "naokiagents/service/core/application/usecases/tickets/resources/attachments/upload"
	"naokiagents/service/core/domain/storageobject"
	"naokiagents/service/core/domain/thread"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) UploadAttachment(w http.ResponseWriter, r *http.Request) {
	threadID := r.PathValue("threadId")
	if !h.authorizeAttachmentUpload(w, r, threadID) {
		return
	}

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	data, ok := readAttachmentImageBody(w, r)
	if !ok {
		return
	}

	uc := di.MustGet[*uploadattachment.UseCase](scope)
	resp, err := uc.Execute(r.Context(), uploadattachment.Command{
		ActorAccountID: acct.ID,
		ThreadID:       threadID,
		ContentType:    r.Header.Get("Content-Type"),
		Size:           int64(len(data)),
		Content:        bytes.NewReader(data),
	})
	if err != nil {
		writeAttachmentStorageError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, attachmentObjectResponse{
		ObjectID:  resp.ObjectID,
		SignedURL: resp.SignedURL,
	})
}

func (h *Handler) authorizeAttachmentUpload(w http.ResponseWriter, r *http.Request, threadID string) bool {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return false
	}
	tickets := di.MustGet[output.TicketRepository](scope)
	th, err := tickets.GetThreadByID(r.Context(), threadID)
	if err != nil || th == nil {
		httputil.WriteError(w, http.StatusNotFound, "thread not found")
		return false
	}
	if th.Type == thread.TypeAssistant {
		acct, ok := authctx.AccountFromContext(r.Context())
		if !ok {
			httputil.WriteError(w, http.StatusUnauthorized, "authentication required")
			return false
		}
		enf := di.MustGet[output.PermissionEnforcer](scope)
		orgID := input.OrganizationIDFromContext(r.Context())
		if err := enf.Can(r.Context(), acct.ID, orgID, "chat", "use"); err != nil {
			if errors.Is(err, output.ErrForbidden) {
				httputil.WriteError(w, http.StatusForbidden, "forbidden")
			} else {
				httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
			}
			return false
		}
		if th.CreatedBy == nil || *th.CreatedBy != acct.ID {
			httputil.WriteError(w, http.StatusNotFound, "thread not found")
			return false
		}
		return true
	}
	projectID, err := h.projectIDByTicket(r, th.TicketID)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "thread not found")
		return false
	}
	return !h.forbid(w, r, projectID, "tickets", "update")
}

type attachmentObjectResponse struct {
	ObjectID  string `json:"objectId"`
	SignedURL string `json:"signedUrl,omitempty"`
}

func readAttachmentImageBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	limited := http.MaxBytesReader(w, r.Body, storageobject.MaxImageSizeBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			httputil.WriteError(w, http.StatusRequestEntityTooLarge, "image exceeds maximum allowed size")
			return nil, false
		}
		httputil.WriteError(w, http.StatusBadRequest, "failed to read request body")
		return nil, false
	}
	return data, true
}

func writeAttachmentStorageError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, storageobject.ErrUnsupportedContentType):
		httputil.WriteError(w, http.StatusUnsupportedMediaType, err.Error())
	case errors.Is(err, storageobject.ErrTooLarge):
		httputil.WriteError(w, http.StatusRequestEntityTooLarge, err.Error())
	case errors.Is(err, storageobject.ErrEmptyContent),
		errors.Is(err, storageobject.ErrUndecodableImage):
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, thread.ErrHumanMessageNotAllowed):
		httputil.WriteError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		usecasehttperr.WriteUseCaseError(w, err, "upload thread attachment")
	}
}
