package authctx

import (
	"context"

	"naokiagents/core/ports"
)

type ctxKey struct{}

// WithAccount stores the authenticated account in the context.
func WithAccount(ctx context.Context, acct *ports.Account) context.Context {
	return context.WithValue(ctx, ctxKey{}, acct)
}

// AccountFromContext retrieves the authenticated account from the context.
func AccountFromContext(ctx context.Context) (*ports.Account, bool) {
	acct, ok := ctx.Value(ctxKey{}).(*ports.Account)
	return acct, ok
}
