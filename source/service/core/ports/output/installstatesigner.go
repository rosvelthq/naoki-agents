package output

import (
	"context"
	"time"
)

// InstallStatePayload is the data carried in the `state` parameter of the
// VCS App install flow. The signer must guarantee integrity (so a client
// cannot forge a state binding the install to a different user) and bind
// expiry (so a captured state can't be replayed indefinitely).
type InstallStatePayload struct {
	UserID                   string    // Naoki account id of the initiating user
	Nonce                    string    // single-use random value
	ExpiresAt                time.Time // hard expiry (15-30 min)
	InitiatingOrganizationID string    // optional, telemetry only — never used for scoping
}

// InstallStateSigner produces and verifies the opaque `state` token passed
// through the GitHub App install redirect. Implementations must reject
// tampered, expired, or otherwise malformed tokens.
type InstallStateSigner interface {
	Sign(ctx context.Context, payload InstallStatePayload) (string, error)
	Verify(ctx context.Context, token string) (*InstallStatePayload, error)
}
