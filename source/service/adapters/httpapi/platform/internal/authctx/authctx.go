package authctx

import (
	"context"

	"naokiagents/service/core/domain/auth"
)

type contextKey string

const (
	accountKey        contextKey = "account"
	organizationIDKey contextKey = "organizationID"
)

// WithAccount stores the authenticated account in the context.
func WithAccount(ctx context.Context, acct *auth.Account) context.Context {
	return context.WithValue(ctx, accountKey, acct)
}

// AccountFromContext extracts the authenticated account, if present.
func AccountFromContext(ctx context.Context) (*auth.Account, bool) {
	acct, ok := ctx.Value(accountKey).(*auth.Account)
	return acct, ok
}

// WithOrganizationID stores the validated organization ID in the context.
func WithOrganizationID(ctx context.Context, orgID string) context.Context {
	return context.WithValue(ctx, organizationIDKey, orgID)
}

// OrganizationIDFromContext extracts the organization ID, if present.
func OrganizationIDFromContext(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(organizationIDKey).(string)
	return id, ok
}
