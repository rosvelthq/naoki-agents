package authctx

import (
	"context"

	"naokiagents/service/core/domain/auth"
)

type contextKey string

const accountKey contextKey = "account"

// WithAccount stores the authenticated account in the context.
func WithAccount(ctx context.Context, acct *auth.Account) context.Context {
	return context.WithValue(ctx, accountKey, acct)
}

// AccountFromContext extracts the authenticated account, if present.
func AccountFromContext(ctx context.Context) (*auth.Account, bool) {
	acct, ok := ctx.Value(accountKey).(*auth.Account)
	return acct, ok
}
