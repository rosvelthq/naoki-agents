package middleware

import (
	"net/http"

	"naokiagents/adapters/httpapi/platform/internal/authctx"
	"naokiagents/adapters/httpapi/platform/internal/httputil"
	"naokiagents/core/ports/output"
)

// Auth returns middleware that validates the request via the given
// AuthProvider and injects the resulting account into the context.
func Auth(auth output.AuthProvider) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			acct, err := auth.CurrentAccount(r.Context())
			if err != nil {
				httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			ctx := authctx.WithAccount(r.Context(), acct)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
