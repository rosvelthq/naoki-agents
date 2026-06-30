package output

import (
	"context"
	"time"
)

// OAuthStatePayload is the data carried in the `state` parameter of the
// GitHub OAuth (user) flow. Separate from InstallStatePayload on purpose:
// the install flow and the user-OAuth flow are isolated under plan 07, so
// they must use distinct signer instances (distinct secrets), and mixing
// payload types would let a leaked install-state secret forge OAuth states.
//
// UserID is the Naoki account id that started the flow. OrganizationID is
// the organization from which the flow was initiated; unlike the install flow,
// OAuth state carries this value because the repo-link action below requires
// the same (account, organization) pair that started the flow.
type OAuthStatePayload struct {
	UserID         string
	OrganizationID string
	Nonce          string
	ExpiresAt      time.Time
}

// OAuthStateSigner produces and verifies the opaque `state` token passed
// through the GitHub OAuth (user) redirect. Must reject tampered, expired,
// or malformed tokens; failure modes should be indistinguishable to avoid
// oracle behaviour.
type OAuthStateSigner interface {
	Sign(ctx context.Context, payload OAuthStatePayload) (string, error)
	Verify(ctx context.Context, token string) (*OAuthStatePayload, error)
}
