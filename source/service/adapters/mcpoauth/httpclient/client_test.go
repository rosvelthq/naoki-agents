package httpclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"syscall"
	"testing"

	"naokiagents/service/core/ports/output"
)

// asFixture is an in-process HTTPS authorization server + protected resource,
// covering discovery (RFC 9728 + AS metadata), DCR, and token exchange.
func asFixture(t *testing.T) *httptest.Server {
	mux := http.NewServeMux()
	srv := httptest.NewTLSServer(mux)

	mux.HandleFunc("/.well-known/oauth-protected-resource", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"resource":              srv.URL,
			"authorization_servers": []string{srv.URL},
		})
	})
	mux.HandleFunc("/.well-known/oauth-authorization-server", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 srv.URL,
			"authorization_endpoint": srv.URL + "/authorize",
			"token_endpoint":         srv.URL + "/token",
			"registration_endpoint":  srv.URL + "/register",
			"scopes_supported":       []string{"read"},
		})
	})
	mux.HandleFunc("/register", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"client_id": "client-123"})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.FormValue("grant_type") == "authorization_code" && r.FormValue("code_verifier") == "" {
			http.Error(w, "missing verifier", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  "access-abc",
			"refresh_token": "refresh-xyz",
			"expires_in":    3600,
			"token_type":    "Bearer",
		})
	})
	t.Cleanup(srv.Close)
	return srv
}

func TestOAuthFlow_DiscoverRegisterExchange(t *testing.T) {
	srv := asFixture(t)
	// srv.Client() trusts the fixture's self-signed cert; the SSRF guard is
	// exercised separately in TestSSRFControl.
	c := newWithHTTPClient(srv.Client())
	ctx := context.Background()

	d, err := c.Discover(ctx, srv.URL)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if d.TokenEndpoint == "" || d.AuthorizationEndpoint == "" {
		t.Fatalf("incomplete discovery: %+v", d)
	}

	clientID, err := c.Register(ctx, d, "https://naoki.example/callback")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if clientID != "client-123" {
		t.Fatalf("client_id = %q", clientID)
	}

	au := c.AuthorizeURL(d, clientID, "state-1", "challenge-1", "https://naoki.example/callback")
	if !strings.Contains(au, "code_challenge_method=S256") || !strings.Contains(au, "resource=") {
		t.Fatalf("authorize url missing pkce/resource: %s", au)
	}

	tok, err := c.ExchangeCode(ctx, d, clientID, "code-1", "verifier-1", "https://naoki.example/callback")
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if tok.AccessToken != "access-abc" || tok.RefreshToken != "refresh-xyz" || tok.ExpiresAt == nil {
		t.Fatalf("unexpected tokens: %+v", tok)
	}

	fresh, err := c.Refresh(ctx, d, clientID, tok.RefreshToken)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if fresh.AccessToken != "access-abc" {
		t.Fatalf("refresh access = %q", fresh.AccessToken)
	}
}

func TestWellKnown_PreservesPath(t *testing.T) {
	got, err := wellKnown("https://api.example.com/mcp/v1", "oauth-protected-resource")
	if err != nil {
		t.Fatal(err)
	}
	want := "https://api.example.com/.well-known/oauth-protected-resource/mcp/v1"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	cands := wellKnownCandidates("https://as.example.com/auth/v1", "oauth-authorization-server")
	if len(cands) < 2 {
		t.Fatalf("candidates = %v", cands)
	}
	if cands[0] != "https://as.example.com/.well-known/oauth-authorization-server/auth/v1" {
		t.Fatalf("primary = %q", cands[0])
	}
	if cands[1] != "https://as.example.com/auth/v1/.well-known/oauth-authorization-server" {
		t.Fatalf("fallback = %q", cands[1])
	}
}

func TestDiscover_PathBasedResourceAndPRScopes(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)

	mux.HandleFunc("/.well-known/oauth-protected-resource/mcp", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"resource":              srv.URL + "/mcp",
			"authorization_servers": []string{srv.URL + "/auth/v1"},
			"scopes_supported":      []string{"drive.readonly"},
		})
	})
	mux.HandleFunc("/.well-known/oauth-authorization-server/auth/v1", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 srv.URL + "/auth/v1",
			"authorization_endpoint": srv.URL + "/authorize",
			"token_endpoint":         srv.URL + "/token",
		})
	})

	c := newWithHTTPClient(srv.Client())
	d, err := c.Discover(context.Background(), srv.URL+"/mcp")
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if d.Resource != srv.URL+"/mcp" {
		t.Fatalf("resource = %q", d.Resource)
	}
	if len(d.ScopesSupported) != 1 || d.ScopesSupported[0] != "drive.readonly" {
		t.Fatalf("scopes = %v", d.ScopesSupported)
	}
	if d.RegistrationEndpoint != "" {
		t.Fatalf("expected empty registration endpoint")
	}
}

func TestRegister_StaticClientWithoutDCR(t *testing.T) {
	c := newWithHTTPClient(http.DefaultClient, StaticClient{
		IssuerHost:   "accounts.google.com",
		ClientID:     "google-client",
		ClientSecret: "secret",
	})
	id, err := c.Register(context.Background(), output.MCPDiscovery{
		Issuer: "https://accounts.google.com",
	}, "https://naoki.example/callback")
	if err != nil {
		t.Fatal(err)
	}
	if id != "google-client" {
		t.Fatalf("client_id = %q", id)
	}
	au := c.AuthorizeURL(output.MCPDiscovery{
		Issuer:                "https://accounts.google.com",
		AuthorizationEndpoint: "https://accounts.google.com/o/oauth2/v2/auth",
		Resource:              "https://drivemcp.googleapis.com/mcp/v1",
		ScopesSupported:       []string{"https://www.googleapis.com/auth/drive.readonly"},
	}, id, "st", "ch", "https://naoki.example/callback")
	if !strings.Contains(au, "access_type=offline") || !strings.Contains(au, "prompt=consent") {
		t.Fatalf("google authorize url missing offline/consent: %s", au)
	}
}

func TestSSRFControl(t *testing.T) {
	deny := ssrfControl(false)
	cases := []struct {
		addr   string
		denied bool
	}{
		{"127.0.0.1:443", true},
		{"10.0.0.1:443", true},
		{"169.254.169.254:443", true},
		{"[::1]:443", true},
		{"8.8.8.8:443", false},
	}
	for _, c := range cases {
		err := deny("tcp", c.addr, dummyRawConn{})
		if (err != nil) != c.denied {
			t.Errorf("ssrfControl(%s) err=%v denied=%v", c.addr, err, c.denied)
		}
	}
	if err := ssrfControl(true)("tcp", "127.0.0.1:443", dummyRawConn{}); err != nil {
		t.Errorf("allowPrivate should permit loopback: %v", err)
	}
}

type dummyRawConn struct{}

func (dummyRawConn) Control(func(uintptr)) error { return nil }
func (dummyRawConn) Read(func(uintptr) bool) error {
	return nil
}
func (dummyRawConn) Write(func(uintptr) bool) error { return nil }

var _ syscall.RawConn = dummyRawConn{}

// googleShapedFixture is an authorization server that behaves like
// accounts.google.com in the three ways that broke the naive client:
//
//  1. it publishes NO registration_endpoint (no DCR), so the client must fall
//     back to a pre-registered StaticClient;
//  2. its AS metadata lives ONLY at the path-preserving alternate
//     (/auth/v1/.well-known/…), so getJSONFirst must try the RFC insert-path
//     first, get a 404, and recover on the second candidate;
//  3. it is a confidential client: /token answers invalid_client unless
//     client_secret arrives in the form body.
//
// seen records the form values the token endpoint received, per grant type.
func googleShapedFixture(t *testing.T, wantSecret string, seen map[string]url.Values) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)

	// Protected resource at the RFC 9728 insert-path, carrying the scopes.
	mux.HandleFunc("/.well-known/oauth-protected-resource/mcp/v1", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"resource":              srv.URL + "/mcp/v1",
			"authorization_servers": []string{srv.URL + "/auth/v1"},
			"scopes_supported":      []string{"https://www.googleapis.com/auth/drive.readonly"},
		})
	})
	// Deliberately NOT served: /.well-known/oauth-authorization-server/auth/v1
	// Only the path-preserving alternate answers.
	mux.HandleFunc("/auth/v1/.well-known/oauth-authorization-server", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 srv.URL + "/auth/v1",
			"authorization_endpoint": srv.URL + "/o/oauth2/v2/auth",
			"token_endpoint":         srv.URL + "/token",
			// no registration_endpoint: this AS has no DCR
		})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		grant := r.FormValue("grant_type")
		seen[grant] = r.Form
		if r.FormValue("client_secret") != wantSecret {
			// What Google really answers to a confidential client that
			// forgot its secret.
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid_client"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  "at-" + grant,
			"refresh_token": "rt-" + grant,
			"expires_in":    3600,
			"token_type":    "Bearer",
		})
	})
	return srv
}

// End-to-end over the no-DCR confidential-client path: discovery via the
// alternate well-known, Register falling back to the static client,
// AuthorizeURL, then ExchangeCode and Refresh both carrying client_secret.
// Without T0 this fails at Register; without attachClientSecret it fails at
// /token with invalid_client.
func TestOAuthFlow_NoDCRConfidentialClient(t *testing.T) {
	const secret = "gogoog-secret"
	seen := map[string]url.Values{}
	srv := googleShapedFixture(t, secret, seen)

	issuerHost := mustHost(t, srv.URL)
	c := newWithHTTPClient(srv.Client(), StaticClient{
		IssuerHost:   issuerHost,
		ClientID:     "static-client-id",
		ClientSecret: secret,
	})
	ctx := context.Background()

	d, err := c.Discover(ctx, srv.URL+"/mcp/v1")
	if err != nil {
		t.Fatalf("discover (alternate well-known): %v", err)
	}
	if d.RegistrationEndpoint != "" {
		t.Fatalf("fixture should advertise no DCR, got %q", d.RegistrationEndpoint)
	}
	if len(d.ScopesSupported) != 1 || !strings.Contains(d.ScopesSupported[0], "drive.readonly") {
		t.Fatalf("scopes from protected resource = %v", d.ScopesSupported)
	}

	clientID, err := c.Register(ctx, d, "https://naoki.example/v1/mcp/oauth/callback")
	if err != nil {
		t.Fatalf("register must fall back to the static client: %v", err)
	}
	if clientID != "static-client-id" {
		t.Fatalf("client_id = %q", clientID)
	}

	au := c.AuthorizeURL(d, clientID, "state-1", "challenge-1", "https://naoki.example/v1/mcp/oauth/callback")
	if !strings.Contains(au, "code_challenge=challenge-1") || !strings.Contains(au, "resource=") {
		t.Fatalf("authorize url missing PKCE or resource binding: %s", au)
	}

	tok, err := c.ExchangeCode(ctx, d, clientID, "code-1", "verifier-1", "https://naoki.example/v1/mcp/oauth/callback")
	if err != nil {
		t.Fatalf("exchange must send client_secret: %v", err)
	}
	if tok.AccessToken != "at-authorization_code" || tok.RefreshToken != "rt-authorization_code" {
		t.Fatalf("tokens = %+v", tok)
	}
	if got := seen["authorization_code"].Get("client_secret"); got != secret {
		t.Fatalf("exchange client_secret = %q", got)
	}
	if got := seen["authorization_code"].Get("code_verifier"); got != "verifier-1" {
		t.Fatalf("exchange lost the PKCE verifier: %q", got)
	}

	ref, err := c.Refresh(ctx, d, clientID, "rt-authorization_code")
	if err != nil {
		t.Fatalf("refresh must send client_secret: %v", err)
	}
	if ref.AccessToken != "at-refresh_token" {
		t.Fatalf("refreshed = %+v", ref)
	}
	if got := seen["refresh_token"].Get("client_secret"); got != secret {
		t.Fatalf("refresh client_secret = %q", got)
	}
}

// A public client (no secret configured) must NOT invent one: PKCE-only
// vendors reject requests carrying an empty client_secret.
func TestExchangeCode_PublicClientSendsNoSecret(t *testing.T) {
	seen := map[string]url.Values{}
	srv := googleShapedFixture(t, "", seen)

	c := newWithHTTPClient(srv.Client(), StaticClient{
		IssuerHost: mustHost(t, srv.URL),
		ClientID:   "public-client",
	})
	d, err := c.Discover(context.Background(), srv.URL+"/mcp/v1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExchangeCode(context.Background(), d, "public-client", "c", "v", "https://naoki.example/cb"); err != nil {
		t.Fatalf("public client exchange: %v", err)
	}
	if _, present := seen["authorization_code"]["client_secret"]; present {
		t.Fatal("public client must not send a client_secret key at all")
	}
}

func mustHost(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse %q: %v", raw, err)
	}
	return u.Host
}
