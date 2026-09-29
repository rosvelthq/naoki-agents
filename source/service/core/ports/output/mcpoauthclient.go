package output

import (
	"context"
	"encoding/json"
	"time"
)

// MCPDiscovery is the outcome of OAuth discovery for one MCP server: the
// authorization-server metadata needed to drive the flow, plus a raw blob
// cached in the connection row and re-validated at complete.
//
// All URLs in Raw/here are attacker-influenced (the MCP server controls its
// RFC 9728 metadata), so the adapter applies the same SSRF guard + https
// requirement to every discovered endpoint before using it.
type MCPDiscovery struct {
	// Issuer identifies the authorization server (audience/resource binding).
	Issuer string
	// AuthorizationEndpoint is where the browser is sent for consent.
	AuthorizationEndpoint string
	// TokenEndpoint is where code/refresh exchanges happen.
	TokenEndpoint string
	// RegistrationEndpoint enables dynamic client registration (RFC 7591);
	// empty when the server has no DCR endpoint.
	RegistrationEndpoint string
	// Resource is the canonical resource identifier for RFC 8707 audience
	// binding (the protected resource / MCP server URL).
	Resource string
	// ScopesSupported, when advertised, is requested at authorize time.
	ScopesSupported []string
	// Raw is the cacheable metadata blob stored in the connection row.
	Raw json.RawMessage
}

// MCPOAuthTokens is a token exchange/refresh result.
type MCPOAuthTokens struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    *time.Time
}

// MCPOAuthClient performs the OAuth 2.1 authorization-server interactions
// for MCP: discovery (RFC 9728 → AS metadata), dynamic client registration
// (RFC 7591), the authorize URL, and code/refresh token exchange with PKCE
// and RFC 8707 audience binding.
//
// Every network call applies a connect-time SSRF guard and https-only check
// on the (attacker-influenced) discovered URLs, and errors are sanitized.
type MCPOAuthClient interface {
	// Discover fetches protected-resource + authorization-server metadata
	// for an MCP server URL.
	Discover(ctx context.Context, serverURL string) (MCPDiscovery, error)

	// Register performs dynamic client registration against the discovery's
	// registration endpoint and returns a client_id. When the discovery has
	// no registration endpoint, implementations may fall back to a
	// pre-registered static client for that issuer, or return an error.
	Register(ctx context.Context, d MCPDiscovery, redirectURI string) (clientID string, err error)

	// AuthorizeURL builds the browser authorization URL, binding the PKCE
	// code challenge, signed state, redirect URI and RFC 8707 resource.
	AuthorizeURL(d MCPDiscovery, clientID, state, codeChallenge, redirectURI string) string

	// ExchangeCode swaps an authorization code for tokens using the PKCE
	// verifier and resource binding.
	ExchangeCode(ctx context.Context, d MCPDiscovery, clientID, code, codeVerifier, redirectURI string) (MCPOAuthTokens, error)

	// Refresh swaps a refresh token for a fresh token set.
	Refresh(ctx context.Context, d MCPDiscovery, clientID, refreshToken string) (MCPOAuthTokens, error)
}
