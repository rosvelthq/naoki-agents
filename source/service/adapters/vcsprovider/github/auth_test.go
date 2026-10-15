package github

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"io"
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

// generateJWT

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
	// exp is iat+10m with iat≈now-60s, so exp≈now+9m
	wantExpMid := before.Add(9 * time.Minute).Add(-30 * time.Second)
	if exp.Before(wantExpMid.Add(-3*time.Second)) || exp.After(after.Add(9*time.Minute+3*time.Second)) {
		t.Errorf("exp = %v, want ~now+9min (GitHub limits exp-iat to 10min)", exp)
	}
	if d := exp.Sub(iat); d > 10*time.Minute+time.Second || d < 10*time.Minute-time.Second {
		t.Errorf("exp - iat = %v, want ~10min (GitHub max JWT lifetime)", d)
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

// authenticatedClient — cache hit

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

// authenticatedClient — expired entry triggers refresh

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

// repositoryToken — the clone-URL token only reaches its repository

func TestRepositoryToken_RestrictsToRepositoryAndCachesPerRepo(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		raw, _ := io.ReadAll(req.Body)
		bodies = append(bodies, string(raw))
		tok := gh.InstallationToken{
			Token:     gh.Ptr(fmt.Sprintf("repo-token-%d", len(bodies))),
			ExpiresAt: &gh.Timestamp{Time: time.Now().Add(time.Hour)},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(tok) //nolint:errcheck
	}))
	defer srv.Close()
	withDefaultTransport(t, &redirectTransport{serverURL: srv.URL, inner: &http.Transport{}})

	r := &Registry{cfg: Config{AppID: 1}, key: testRSAKey(t), cache: make(map[int64]cachedEntry)}
	ctx := context.Background()

	first, err := r.repositoryToken(ctx, 7, "web")
	if err != nil {
		t.Fatalf("repositoryToken: %v", err)
	}
	again, err := r.repositoryToken(ctx, 7, "web")
	if err != nil || again != first {
		t.Fatalf("second call = %q, %v; want cached %q", again, err, first)
	}
	other, err := r.repositoryToken(ctx, 7, "api")
	if err != nil || other == first {
		t.Fatalf("other repo = %q, %v; want a distinct token", other, err)
	}

	if len(bodies) != 2 {
		t.Fatalf("token requests = %d, want 2 (one per repository)", len(bodies))
	}
	for i, want := range []string{"web", "api"} {
		var opts gh.InstallationTokenOptions
		if err := json.Unmarshal([]byte(bodies[i]), &opts); err != nil {
			t.Fatalf("request %d body %q: %v", i, bodies[i], err)
		}
		if len(opts.Repositories) != 1 || opts.Repositories[0] != want {
			t.Errorf("request %d repositories = %v, want [%s]", i, opts.Repositories, want)
		}
	}
	if _, shared := r.cache[7]; shared {
		t.Error("clone-URL tokens must not populate the API's installation cache")
	}
}

func TestRepositoryToken_RetriesWhileANewRepositoryIsNotYetVisible(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			w.WriteHeader(http.StatusUnprocessableEntity)
			w.Write([]byte(`{"message":"There is at least one repository that does not exist or is not accessible to the parent installation."}`)) //nolint:errcheck
			return
		}
		json.NewEncoder(w).Encode(gh.InstallationToken{ //nolint:errcheck
			Token:     gh.Ptr("fresh-repo-token"),
			ExpiresAt: &gh.Timestamp{Time: time.Now().Add(time.Hour)},
		})
	}))
	defer srv.Close()
	withDefaultTransport(t, &redirectTransport{serverURL: srv.URL, inner: &http.Transport{}})
	orig := repoTokenBackoff
	repoTokenBackoff = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { repoTokenBackoff = orig })

	r := &Registry{cfg: Config{AppID: 1}, key: testRSAKey(t), cache: make(map[int64]cachedEntry)}
	tok, err := r.repositoryToken(context.Background(), 7, "just-created")
	if err != nil || tok != "fresh-repo-token" {
		t.Fatalf("repositoryToken = %q, %v; want the token after one retry", tok, err)
	}
	if calls != 2 {
		t.Errorf("mint calls = %d, want 2", calls)
	}
}
