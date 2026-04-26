package output

import (
	"context"

	"naokiagents/service/core/domain/vcs"
)

// VCSUserIdentityRepository persists per-account VCS user identities
// (plan 07). One row per (account_id, provider). The provider-native user id
// is stored in vcs.UserIdentity.AccountRID. Tokens are stored so the server
// can re-query the provider per request when validating link actions; no
// endpoint ever returns the access token.
type VCSUserIdentityRepository interface {
	// Upsert inserts or refreshes the identity keyed by (account_id, provider).
	// Returns the row id.
	Upsert(ctx context.Context, ident vcs.UserIdentity) (string, error)

	// GetByAccount returns the identity for (account_id, provider) or nil if
	// the user has not connected yet.
	GetByAccount(ctx context.Context, accountID string, provider vcs.ProviderKind) (*vcs.UserIdentity, error)

	// Delete removes the identity (e.g. on disconnect or revocation).
	Delete(ctx context.Context, id string) error
}
