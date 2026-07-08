package output

import (
	"context"
	"time"
)

// MCPOAuthStatePayload is carried in the `state` parameter of the MCP OAuth
// flow. It binds the flow to a specific (organization, project, server) and
// the account that started it. The PKCE verifier is NOT here — it lives
// server-side in the connection row; the state only travels the browser and
// is signed (not encrypted).
type MCPOAuthStatePayload struct {
	AccountID      string
	OrganizationID string
	ProjectID      string
	ServerName     string
	Nonce          string
	ExpiresAt      time.Time
}

// MCPOAuthStateSigner produces and verifies the opaque `state` token for the
// MCP OAuth flow. It uses a dedicated secret so it cannot cross-forge with
// the GitHub install/OAuth signers. Failure modes must be indistinguishable
// (no oracle).
type MCPOAuthStateSigner interface {
	Sign(ctx context.Context, payload MCPOAuthStatePayload) (string, error)
	Verify(ctx context.Context, token string) (*MCPOAuthStatePayload, error)
}
