// Package images serves the org-scoped image endpoints: multipart
// upload, signed-URL fetch, and delete. Handlers are stateless — they
// resolve the media use cases from the request's DI scope, so cross-org
// isolation is inherited from the org-scoped repository bound to that
// scope by middleware.Organization.
package images

import (
	"errors"
	"net/http"

	"naokiagents/service/core/application/usecases/media/mediaerrs"
)

type Handler struct{}

func NewHandler() *Handler { return &Handler{} }

// statusFor maps use-case errors to HTTP status. A missing (or cross-org)
// image is 404; everything else falls back to defaultStatus.
func statusFor(err error, defaultStatus int) int {
	if errors.Is(err, mediaerrs.ErrImageNotFound) {
		return http.StatusNotFound
	}
	return defaultStatus
}
