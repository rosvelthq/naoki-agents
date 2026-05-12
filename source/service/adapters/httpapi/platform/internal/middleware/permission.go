package middleware

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/core/ports/output"
)

// RequirePermission returns middleware that enforces an org-level permission.
func RequirePermission(enforcer output.PermissionEnforcer, resource, action string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			acct, ok := authctx.AccountFromContext(r.Context())
			if !ok {
				httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
				return
			}

			orgID, ok := authctx.OrganizationIDFromContext(r.Context())
			if !ok {
				httputil.WriteError(w, http.StatusBadRequest, "missing organization context")
				return
			}

			if err := enforcer.Can(r.Context(), acct.ID, orgID, resource, action); err != nil {
				httputil.WriteError(w, http.StatusForbidden, err.Error())
				return
			}

			next(w, r)
		}
	}
}

// RequireProjectPermission returns middleware that enforces a project-level permission.
func RequireProjectPermission(enforcer output.PermissionEnforcer, resource, action string) func(http.HandlerFunc) http.HandlerFunc {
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

			if err := enforcer.CanInProject(r.Context(), acct.ID, projectID, resource, action); err != nil {
				httputil.WriteError(w, http.StatusForbidden, err.Error())
				return
			}

			next(w, r)
		}
	}
}
