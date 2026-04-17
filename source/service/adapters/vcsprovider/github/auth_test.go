package github

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	gh "github.com/google/go-github/v68/github"
)

// testRSAKey generates a throwaway RSA key for use in tests.
func testRSAKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}
	return key
}

// redirectTransport rewrites every request's scheme and host to serverURL,
// then forwards via a fresh http.Transport (not http.DefaultTransport).
type redirectTransport struct {
	serverURL string
	inner     *http.Transport
}

func (rt *redirectTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req2 := req.Clone(req.Context())
	u, _ := url.Parse(rt.serverURL)
	req2.URL.Scheme = u.Scheme
	req2.URL.Host = u.Host
	return rt.inner.RoundTrip(req2)
}

// installationTokenServer returns a test HTTP server that responds to any
// request with a fake InstallationToken expiring at expiry.
func installationTokenServer(t *testing.T, expiry time.Time) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := gh.InstallationToken{
			Token:     gh.Ptr("fake-installation-token"),
			ExpiresAt: &gh.Timestamp{Time: expiry},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(tok) //nolint:errcheck
	}))
}

// withDefaultTransport replaces http.DefaultTransport for the duration of the
// test and restores the original in a t.Cleanup.
func withDefaultTransport(t *testing.T, rt http.RoundTripper) {
	t.Helper()
	orig := http.DefaultTransport
	http.DefaultTransport = rt
	t.Cleanup(func() { http.DefaultTransport = orig })
}

// ---------------------------------------------------------------------------
// generateJWT
// ---------------------------------------------------------------------------

func TestGenerateJWT_Claims(t *testing.T) {
	key := testRSAKey(t)
	appID := int64(12345)

	before := time.Now()
	tokenStr, err := generateJWT(appID, key)
	if err != nil {
		t.Fatalf("generateJWT: %v", err)
	}
	after := time.Now()

	parser := jwt.NewParser()
	token, _, err := parser.ParseUnverified(tokenStr, &jwt.RegisteredClaims{})
	if err != nil {
		t.Fatalf("parse JWT: %v", err)
	}

	claims, ok := token.Claims.(*jwt.RegisteredClaims)
	if !ok {
		t.Fatal("unexpected claims type")
	}

	if claims.Issuer != "12345" {
		t.Errorf("iss = %q, want %q", claims.Issuer, "12345")
	}

	iat := claims.IssuedAt.Time
	if iat.Before(before.Add(-62*time.Second)) || iat.After(after.Add(-58*time.Second)) {
		t.Errorf("iat = %v, want ~now-60s (before=%v after=%v)", iat, before, after)
	}

	exp := claims.ExpiresAt.Time
	if exp.Before(before.Add(10*time.Minute-2*time.Second)) || exp.After(after.Add(10*time.Minute+2*time.Second)) {
		t.Errorf("exp = %v, want ~now+10min", exp)
	}

	if token.Method != jwt.SigningMethodRS256 {
		t.Errorf("signing method = %v, want RS256", token.Method)
	}
}

func TestGenerateJWT_Verifiable(t *testing.T) {
	key := testRSAKey(t)
	tokenStr, err := generateJWT(42, key)
	if err != nil {
		t.Fatalf("generateJWT: %v", err)
	}

	_, err = jwt.Parse(tokenStr, func(_ *jwt.Token) (any, error) {
		return &key.PublicKey, nil
	})
	if err != nil {
		t.Errorf("JWT not verifiable with its own public key: %v", err)
	}
}

// ---------------------------------------------------------------------------
// authenticatedClient — cache hit
// ---------------------------------------------------------------------------

func TestAuthenticatedClient_CacheHit(t *testing.T) {
	r := &Registry{
		cfg:   Config{AppID: 1},
		key:   testRSAKey(t),
		cache: make(map[int64]cachedEntry),
	}

	fakeClient := gh.NewClient(nil)
	r.cache[42] = cachedEntry{
		client: fakeClient,
		expiry: time.Now().Add(1 * time.Hour),
	}

	got, err := r.authenticatedClient(context.Background(), 42)
	if err != nil {
		t.Fatalf("authenticatedClient: %v", err)
	}
	if got != fakeClient {
		t.Error("expected the cached client to be returned without a new API call")
	}
}

// ---------------------------------------------------------------------------
// authenticatedClient — expired entry triggers refresh
// ---------------------------------------------------------------------------

func TestAuthenticatedClient_RefreshesExpiredEntry(t *testing.T) {
	newExpiry := time.Now().Add(1 * time.Hour)
	srv := installationTokenServer(t, newExpiry)
	defer srv.Close()

	withDefaultTransport(t, &redirectTransport{
		serverURL: srv.URL,
		inner:     &http.Transport{},
	})

	r := &Registry{
		cfg:   Config{AppID: 1},
		key:   testRSAKey(t),
		cache: make(map[int64]cachedEntry),
	}

	// Seed a stale entry.
	r.cache[99] = cachedEntry{
		client: gh.NewClient(nil),
		expiry: time.Now().Add(-1 * time.Minute),
	}

	client, err := r.authenticatedClient(context.Background(), 99)
	if err != nil {
		t.Fatalf("authenticatedClient: %v", err)
	}
	if client == nil {
		t.Fatal("expected a non-nil refreshed client")
	}

	r.mu.RLock()
	entry := r.cache[99]
	r.mu.RUnlock()

	wantExpiry := newExpiry.Add(-5 * time.Minute)
	if entry.expiry.Before(wantExpiry.Add(-2*time.Second)) || entry.expiry.After(wantExpiry.Add(2*time.Second)) {
		t.Errorf("cache expiry = %v, want ~%v (token expiry minus 5min)", entry.expiry, wantExpiry)
	}
}
