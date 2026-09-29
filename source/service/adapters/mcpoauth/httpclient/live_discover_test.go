package httpclient

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// Live Discover against public MCP OAuth endpoints. Opt-in:
//
//	MCP_OAUTH_LIVE=1 go test ./adapters/mcpoauth/httpclient/ -run LiveDiscover -count=1
func TestLiveDiscover_MobbinDriveNotion(t *testing.T) {
	if os.Getenv("MCP_OAUTH_LIVE") != "1" {
		t.Skip("set MCP_OAUTH_LIVE=1 to run live discovery probes")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	c := New(false)

	cases := []struct {
		name           string
		serverURL      string
		wantIssuerHost string
		wantAuthPath   string // substring of authorization endpoint
		wantReg        bool   // registration_endpoint expected non-empty
	}{
		{
			name:           "mobbin",
			serverURL:      "https://api.mobbin.com/mcp",
			wantIssuerHost: "ujasntkfphywizsdaapi.supabase.co",
			wantAuthPath:   "authorize",
			wantReg:        true,
		},
		{
			name:           "google-drive",
			serverURL:      "https://drivemcp.googleapis.com/mcp/v1",
			wantIssuerHost: "accounts.google.com",
			wantAuthPath:   "oauth",
			wantReg:        false,
		},
		{
			name:           "notion",
			serverURL:      "https://mcp.notion.com/mcp",
			wantIssuerHost: "mcp.notion.com",
			wantAuthPath:   "authorize",
			wantReg:        true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, err := c.Discover(ctx, tc.serverURL)
			if err != nil {
				t.Fatalf("Discover(%s): %v", tc.serverURL, err)
			}
			if d.Issuer == "" || !strings.Contains(d.Issuer, tc.wantIssuerHost) {
				t.Fatalf("issuer = %q, want host %q", d.Issuer, tc.wantIssuerHost)
			}
			if d.AuthorizationEndpoint == "" || !strings.Contains(d.AuthorizationEndpoint, tc.wantAuthPath) {
				t.Fatalf("authorization_endpoint = %q", d.AuthorizationEndpoint)
			}
			if d.TokenEndpoint == "" {
				t.Fatal("token_endpoint empty")
			}
			if tc.wantReg && d.RegistrationEndpoint == "" {
				t.Fatal("expected registration_endpoint for DCR vendor")
			}
			if !tc.wantReg && d.RegistrationEndpoint != "" {
				t.Fatalf("unexpected registration_endpoint %q for no-DCR vendor", d.RegistrationEndpoint)
			}
			t.Logf("issuer=%s auth=%s token=%s reg=%q scopes=%v",
				d.Issuer, d.AuthorizationEndpoint, d.TokenEndpoint, d.RegistrationEndpoint, d.ScopesSupported)
		})
	}
}

// Live discovery against Google feeding the static-client fallback: proves the
// issuer host we hardcode in wire/infra.go actually matches what
// accounts.google.com publishes, and that Register resolves to the
// pre-registered client instead of erroring on the missing DCR endpoint.
// Register makes no network call on this path, so no real credentials are
// needed — only the client_id string has to travel through.
//
//	MCP_OAUTH_LIVE=1 go test ./adapters/mcpoauth/httpclient/ -run LiveGoogleStatic -count=1
func TestLiveGoogleStaticClientResolves(t *testing.T) {
	if os.Getenv("MCP_OAUTH_LIVE") != "1" {
		t.Skip("set MCP_OAUTH_LIVE=1 to run live discovery probes")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// The exact literal wire/infra.go configures.
	const issuerHost = "accounts.google.com"
	c := New(false, StaticClient{
		IssuerHost:   issuerHost,
		ClientID:     "placeholder.apps.googleusercontent.com",
		ClientSecret: "placeholder-secret",
	})

	d, err := c.Discover(ctx, "https://drivemcp.googleapis.com/mcp/v1")
	if err != nil {
		t.Fatalf("live discover: %v", err)
	}
	if d.RegistrationEndpoint != "" {
		t.Fatalf("google grew a DCR endpoint (%q) — the static client is no longer needed", d.RegistrationEndpoint)
	}

	clientID, err := c.Register(ctx, d, "https://api.stg.rosvelt.com/v1/mcp/oauth/callback")
	if err != nil {
		t.Fatalf("static fallback did not fire for live issuer %q: %v", d.Issuer, err)
	}
	if clientID != "placeholder.apps.googleusercontent.com" {
		t.Fatalf("client_id = %q", clientID)
	}

	// Google advertises client_secret_post, which is what attachClientSecret
	// produces; assert the authorize URL carries PKCE + the offline/consent
	// pair that yields a refresh token.
	au := c.AuthorizeURL(d, clientID, "state", "challenge", "https://api.stg.rosvelt.com/v1/mcp/oauth/callback")
	for _, want := range []string{"code_challenge=challenge", "access_type=offline", "prompt=consent", "client_id=placeholder"} {
		if !strings.Contains(au, want) {
			t.Fatalf("authorize url missing %q: %s", want, au)
		}
	}
	t.Logf("issuer=%s scopes=%v", d.Issuer, d.ScopesSupported)
}
