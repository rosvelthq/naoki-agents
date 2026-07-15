package middleware

import (
	"errors"
	"fmt"
	"log"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

// RequirePermission returns middleware that enforces an org-level permission.
func RequirePermission(resource, action string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			acct, ok := authctx.AccountFromContext(r.Context())
			if !ok {
				httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
				return
			}

			scope, err := requestscope.Get(r.Context())
			if err != nil {
				requestscope.WriteMissingScope(w)
				return
			}

			enforcer := di.MustGet[output.PermissionEnforcer](scope)

			if err := enforcer.Can(r.Context(), acct.ID, di.MustGet[input.CurrentOrganization](scope).ID(), resource, action); err != nil {
				if errors.Is(err, output.ErrForbidden) {
					httputil.WriteError(w, http.StatusForbidden, "forbidden")
				} else {
					log.Printf("permission check error: %v", err)
					httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
				}
				return
			}

			next(w, r)
		}
	}
}

// RequireProjectPermission returns middleware that enforces a project-level permission.
func RequireProjectPermission(resource, action string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			acct, ok := authctx.AccountFromContext(r.Context())
			if !ok {
				httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
				return
			}

			projectID := r.PathValue("projectId")
			if projectID == "" {
				httputil.WriteError(w, http.StatusBadRequest, "missing project id")
				return
			}

			scope, err := requestscope.Get(r.Context())
			if err != nil {
				requestscope.WriteMissingScope(w)
				return
			}

			enforcer := di.MustGet[output.PermissionEnforcer](scope)

			if err := enforcer.CanInProject(r.Context(), acct.ID, projectID, resource, action); err != nil {
				if errors.Is(err, output.ErrProjectNotFound) {
					httputil.WriteError(w, http.StatusNotFound, fmt.Sprintf("project not found: %s", projectID))
				} else if errors.Is(err, output.ErrForbidden) {
					httputil.WriteError(w, http.StatusForbidden, "forbidden")
				} else {
					log.Printf("permission check error: %v", err)
					httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
				}
				return
			}

			next(w, r)
		}
	}
}
