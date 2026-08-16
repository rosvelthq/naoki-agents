package middleware

import (
	"log"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

// RequireOwner allows only the organization owner after authMw + orgMw.
func RequireOwner(next http.HandlerFunc) http.HandlerFunc {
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
		org := di.MustGet[input.CurrentOrganization](scope)
		ok, err = enforcer.IsOwner(r.Context(), acct.ID, org.ID())
		if err != nil {
			log.Printf("owner check error: %v", err)
			httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		if !ok {
			httputil.WriteError(w, http.StatusForbidden, "forbidden")
			return
		}
		next(w, r)
	}
}
