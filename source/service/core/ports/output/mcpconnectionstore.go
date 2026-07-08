package output

import (
	"context"
	"encoding/json"
	"time"
)

// MCPConnection is the system-owned connection state of one MCP server
// (a row of wsp_mcp_server_connections), projected without ciphertext.
// Only the resolve path (server-side, at call time) ever decrypts
// tokens; this struct exposes facts, not secrets.
type MCPConnection struct {
	ServerID string
	// Handshake is 'pending' or 'completed' (in-flight OAuth state).
	Handshake string
	// Discovery is the cached RFC 9728 / AS metadata (nil when absent).
	Discovery json.RawMessage
	// ClientID is the dynamic client registration result (may be empty).
	ClientID string
	// HasLiveToken reports whether an access token is present and either
	// unexpired or refreshable. PR 2 has no tokens, so this is false.
	HasLiveToken bool
	// ExpiresAt is the access token expiry, when known.
	ExpiresAt *time.Time
}

// HasDiscovery reports whether OAuth discovery metadata has been cached.
func (c *MCPConnection) HasDiscovery() bool {
	return c != nil && len(c.Discovery) > 0
}

// MCPHandshake is the in-flight OAuth authorization state consumed once at
// `complete`. The PKCE verifier is stored server-side (never in the browser
// state) per the security plan.
type MCPHandshake struct {
	ServerID     string
	ClientID     string
	CodeVerifier string
	// Discovery is the AS metadata cached at `start` and re-validated at
	// `complete`.
	Discovery json.RawMessage
}

// MCPTokens is a token set persisted (encrypted) for a connected server.
type MCPTokens struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    *time.Time
}

// MCPConnectionStore is the sole gateway to wsp_mcp_server_connections.
// Discovery-scoped methods back inspect/status; the OAuth methods back the
// authorization flow and runtime token resolution. Cleartext tokens leave
// only through AccessTokenFor, called server-side at tool-call time.
type MCPConnectionStore interface {
	// Get returns the connection for a server, or nil when no row exists.
	Get(ctx context.Context, organizationID, serverID string) (*MCPConnection, error)

	// UpsertDiscovery caches the discovery metadata for a server (probe
	// 401 → RFC 9728 cache). Creates the row with handshake='pending'
	// when absent.
	UpsertDiscovery(ctx context.Context, organizationID, serverID string, discovery json.RawMessage) error

	// DeleteByServer removes the connection row. Optional: the FK
	// ON DELETE CASCADE already clears it on server delete. Idempotent.
	DeleteByServer(ctx context.Context, organizationID, serverID string) error

	// BeginHandshake persists the in-flight authorization state
	// (handshake='pending', client_id, PKCE verifier, discovery cache).
	// Overwrites any prior pending handshake for the server.
	BeginHandshake(ctx context.Context, organizationID string, h MCPHandshake) error

	// ConsumeHandshake reads and clears the pending handshake for a server
	// (single use). Returns nil when there is no pending handshake.
	ConsumeHandshake(ctx context.Context, organizationID, serverID string) (*MCPHandshake, error)

	// SaveTokens encrypts and stores the token set, marking the handshake
	// completed. client_id is retained.
	SaveTokens(ctx context.Context, organizationID, serverID string, t MCPTokens) error

	// AccessTokenFor decrypts and returns the current token set for a
	// server, or nil when none is stored. The caller (service) decides
	// whether to refresh based on ExpiresAt.
	AccessTokenFor(ctx context.Context, organizationID, serverID string) (*MCPTokens, error)
}
