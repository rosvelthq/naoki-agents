package vcs

import "time"

// UserIdentity is the per-Naoki-account record of a linked VCS user identity
// (e.g. a GitHub OAuth connection). It is the "gate" that turns a global,
// hidden installation into something a user can actually link to projects
// within an organization — see plan 07. The provider access token is stored so the
// server can re-query the provider per request when validating link actions;
// it is never returned by any endpoint and must stay out of logs.
type UserIdentity struct {
	ID             string
	AccountID      string       // Naoki account id
	Provider       ProviderKind // only GITHUB is wired today
	AccountRID     int64        // provider-native user id (the remote id)
	Login          string       // provider-native login (audit / UI only)
	AccessToken    string       // opaque OAuth access token (sensitive)
	Scopes         []string     // scopes granted by the user
	TokenExpiresAt *time.Time   // nil if the provider returned no expiry
	// RefreshToken renews AccessToken once it expires (sensitive, single use).
	// Empty when the provider issues non-expiring tokens.
	RefreshToken          string
	RefreshTokenExpiresAt *time.Time
	CreatedAt             time.Time
	UpdatedAt             time.Time
}
