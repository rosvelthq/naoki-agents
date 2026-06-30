// Package requestscope is the HTTP adapter DI boundary: Set once, Get or fail.
package requestscope

import (
	"context"
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/infrastructure/di"
)

var (
	ErrMissing    = errors.New("request scope not set")
	ErrAlreadySet = errors.New("request scope already set")
)

// Set stores an org-scoped DI scope on the request context. Fails if already set.
func Set(ctx context.Context, s *di.Scope) (context.Context, error) {
	if s == nil {
		return ctx, errors.New("nil scope")
	}
	if _, ok := di.ScopeFromContext(ctx); ok {
		return ctx, ErrAlreadySet
	}
	return di.WithScope(ctx, s), nil
}

// Get returns the org-scoped DI scope or ErrMissing.
func Get(ctx context.Context) (*di.Scope, error) {
	s, ok := di.ScopeFromContext(ctx)
	if !ok {
		return nil, ErrMissing
	}
	return s, nil
}

// WriteMissingScope responds when the org-scoped DI scope is not bound on the request.
func WriteMissingScope(w http.ResponseWriter) {
	httputil.WriteError(w, http.StatusForbidden, "missing organization context")
}
