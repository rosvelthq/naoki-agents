// Package avatars serves the account-avatar endpoints (/v1/me/avatar). These
// are auth tier: owner-only, no X-Organization-Id (D-19). The handler holds its
// use cases directly because these routes carry no organization scope.
package avatars

import (
	"bytes"
	"errors"
	"io"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	get "naokiagents/service/core/application/usecases/identity/resources/avatars/get"
	remove "naokiagents/service/core/application/usecases/identity/resources/avatars/remove"
	set "naokiagents/service/core/application/usecases/identity/resources/avatars/set"
	"naokiagents/service/core/domain/storageobject"
)

type Handler struct {
	set    *set.UseCase
	get    *get.UseCase
	remove *remove.UseCase
}

func NewHandler(setUC *set.UseCase, getUC *get.UseCase, removeUC *remove.UseCase) *Handler {
	return &Handler{set: setUC, get: getUC, remove: removeUC}
}

type avatarResponse struct {
	ObjectID  string `json:"objectId"`
	SignedURL string `json:"signedUrl,omitempty"`
}

type avatarURLResponse struct {
	HasImage  bool   `json:"hasImage"`
	SignedURL string `json:"signedUrl,omitempty"`
}

// Put sets or replaces the caller's avatar. The body is the raw image bytes;
// Content-Type identifies the format. Size is enforced at read time.
func (h *Handler) Put(w http.ResponseWriter, r *http.Request) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	data, ok := readImageBody(w, r)
	if !ok {
		return
	}

	resp, err := h.set.Execute(r.Context(), set.Command{
		AccountID:   acct.ID,
		ContentType: r.Header.Get("Content-Type"),
		Size:        int64(len(data)),
		Content:     bytes.NewReader(data),
	})
	if err != nil {
		writeStorageError(w, err, "set avatar")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, avatarResponse{ObjectID: resp.ObjectID, SignedURL: resp.SignedURL})
}

// Get returns a signed URL for the caller's avatar. When no avatar is set it
// returns 200 with hasImage=false (not 404), so clients can poll without
// logging a spurious error.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	resp, err := h.get.Execute(r.Context(), get.Command{AccountID: acct.ID})
	if err != nil {
		writeStorageError(w, err, "get avatar")
		return
	}
	if !resp.HasAvatar {
		// "No avatar" is a normal state, not an error: return 200 with
		// hasImage=false so clients don't log a spurious 404 on every poll.
		httputil.WriteJSON(w, http.StatusOK, avatarURLResponse{HasImage: false})
		return
	}
	httputil.WriteJSON(w, http.StatusOK, avatarURLResponse{HasImage: true, SignedURL: resp.SignedURL})
}

// Delete removes the caller's avatar.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	if _, err := h.remove.Execute(r.Context(), remove.Command{AccountID: acct.ID}); err != nil {
		writeStorageError(w, err, "remove avatar")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// readImageBody reads the request body capped at the max image size and reports
// a client error if the cap is exceeded.
func readImageBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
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

// writeStorageError maps storage domain validation errors to HTTP status codes,
// falling back to the shared use-case error mapper.
func writeStorageError(w http.ResponseWriter, err error, op string) {
	switch {
	case errors.Is(err, storageobject.ErrUnsupportedContentType):
		httputil.WriteError(w, http.StatusUnsupportedMediaType, err.Error())
	case errors.Is(err, storageobject.ErrTooLarge):
		httputil.WriteError(w, http.StatusRequestEntityTooLarge, err.Error())
	case errors.Is(err, storageobject.ErrEmptyContent),
		errors.Is(err, storageobject.ErrUndecodableImage):
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	default:
		usecasehttperr.WriteUseCaseError(w, err, op)
	}
}
