// Package projectruntime serves the project-scoped runtime
// configuration endpoints — the env vars and secret references that
// back NAOKIFILE WORKFLOWS.ENVIRONMENT resolution at job start. Values for
// envs are visible; values for secrets are not (the vault Resolve path
// is the only code path that exposes cleartext, and it is server-side
// only at job start).
package projectruntime

import (
	"errors"
	"net/http"

	"naokiagents/service/core/application/usecases/projects/projecterrs"
)

type Handler struct{}

func NewHandler() *Handler { return &Handler{} }

// statusFor maps use-case errors to HTTP status. ErrProjectNotFound
// always becomes 404; everything else falls back to defaultStatus —
// callers pass 500 for read paths and 400 for write paths where input
// validation is the more likely cause.
func statusFor(err error, defaultStatus int) int {
	if errors.Is(err, projecterrs.ErrProjectNotFound) {
		return http.StatusNotFound
	}
	return defaultStatus
}
