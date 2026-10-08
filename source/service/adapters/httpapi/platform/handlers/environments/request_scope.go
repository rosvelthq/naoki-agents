package environments

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/infrastructure/di"
)

// RequestScope exposes the request-bound organization scope to the presentation
// composition root when it wires proxy operations.
func RequestScope(r *http.Request) (di.Resolver, error) {
	return requestscope.Get(r.Context())
}
