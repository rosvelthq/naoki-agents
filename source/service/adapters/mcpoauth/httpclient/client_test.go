package httpclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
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
