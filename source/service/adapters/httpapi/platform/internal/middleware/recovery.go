package middleware

import (
	"log"
	"net/http"
	"runtime/debug"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
)

// Recovery returns middleware that recovers from panics, logs the stack trace,
// and returns a JSON 500 error instead of an empty response.
func Recovery() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					log.Printf("panic recovered: %v\n%s", rec, debug.Stack())
					httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
