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

	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/variable"
)

type Handler struct {
	// mcpOAuthEnabled reports whether the MCP OAuth use cases are wired
	// (an OAuth state secret is configured). Gates the oauth routes.
	mcpOAuthEnabled bool
	// mcpOAuthCallbackRedirectURL is the workbench URL the public MCP OAuth
	// callback bounces the browser to (preserving code+state). Empty ⇒ the
	// callback route reports not-configured.
	mcpOAuthCallbackRedirectURL string
}

func NewHandler() *Handler { return &Handler{} }

// WithMcpOAuth enables the MCP OAuth routes and sets the workbench redirect
// target for the public callback.
func (h *Handler) WithMcpOAuth(callbackRedirectURL string) *Handler {
	h.mcpOAuthEnabled = true
	h.mcpOAuthCallbackRedirectURL = callbackRedirectURL
	return h
}

// McpOAuthEnabled reports whether the MCP OAuth routes should be registered.
func (h *Handler) McpOAuthEnabled() bool { return h.mcpOAuthEnabled }

// statusFor maps use-case errors to HTTP status. ErrProjectNotFound
// always becomes 404; everything else falls back to defaultStatus —
// callers pass 500 for read paths and 400 for write paths where input
// validation is the more likely cause.
func statusFor(err error, defaultStatus int) int {
	if errors.Is(err, project.ErrNotFound) || errors.Is(err, variable.ErrRepositoryNotLinked) {
		return http.StatusNotFound
	}
	return defaultStatus
}
