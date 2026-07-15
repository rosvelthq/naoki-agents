package middleware

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/infrastructure/di"
)

// Scope owns DI scope lifetime for one HTTP request: NewScope → bind →
// next → Close when ServeHTTP returns (response completed for this unit of work).
func Scope(container *di.Container) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			s := container.NewScope()
			defer func() { _ = s.Close() }()

			ctx, err := requestscope.Set(r.Context(), s)
			if err != nil {
				httputil.WriteError(w, http.StatusInternalServerError, "failed to bind request scope")
				return
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
