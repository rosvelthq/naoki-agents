package github

import (
	"context"
	"crypto/rsa"
	"fmt"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
	gh "github.com/google/go-github/v68/github"
)

// generateJWT creates a short-lived JWT signed with the GitHub App's private key.
// The JWT is used to authenticate as the App itself (not an installation).
//
// GitHub rejects JWTs where (exp - iat) exceeds 10 minutes. A common bug is
// setting iat in the past for clock skew *and* exp at now+10m, which yields an
// 11-minute span and triggers: 401 "'exp' is too far in the future".
func generateJWT(appID int64, key *rsa.PrivateKey) (string, error) {
	iat := time.Now().Add(-60 * time.Second) // clock skew tolerance
	claims := jwt.RegisteredClaims{
		IssuedAt:  jwt.NewNumericDate(iat),
		ExpiresAt: jwt.NewNumericDate(iat.Add(10 * time.Minute)), // strictly ≤10m after iat
		Issuer:    fmt.Sprintf("%d", appID),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	signed, err := token.SignedString(key)
	if err != nil {
		return "", fmt.Errorf("sign JWT: %w", err)
	}
	return signed, nil
}

// authenticatedClient returns a github.Client authenticated for the given
// installation. Cached clients are reused if their token has not expired.
func (r *Registry) authenticatedClient(ctx context.Context, installationID int64) (*gh.Client, error) {
	client, _, err := r.installationCredentials(ctx, installationID)
	return client, err
}

// installationToken returns only the raw installation access token. Used by
// the git workspace flow to embed credentials into clone URLs.
func (r *Registry) installationToken(ctx context.Context, installationID int64) (string, error) {
	_, tok, err := r.installationCredentials(ctx, installationID)
	return tok, err
}

// installationCredentials returns the cached (client, token) pair for the
// installation, renewing via a JWT-signed CreateInstallationToken call when
// the cached entry is missing or about to expire.
func (r *Registry) installationCredentials(ctx context.Context, installationID int64) (*gh.Client, string, error) {
	r.mu.RLock()
	if entry, ok := r.cache[installationID]; ok && time.Now().Before(entry.expiry) {
		r.mu.RUnlock()
		return entry.client, entry.token, nil
	}
	r.mu.RUnlock()

	r.mu.Lock()
	defer r.mu.Unlock()

	// Double-check after acquiring write lock.
	if entry, ok := r.cache[installationID]; ok && time.Now().Before(entry.expiry) {
		return entry.client, entry.token, nil
	}

	jwtToken, err := generateJWT(r.cfg.AppID, r.key)
	if err != nil {
		return nil, "", err
	}

	// Use the JWT to create an installation access token via the GitHub API.
	appTransport := &jwtTransport{token: jwtToken}
	appClient := gh.NewClient(&http.Client{Transport: appTransport})

	tok, _, err := appClient.Apps.CreateInstallationToken(ctx, installationID, nil)
	if err != nil {
		return nil, "", fmt.Errorf("create installation token for %d: %w", installationID, err)
	}

	rawToken := tok.GetToken()
	client := gh.NewClient(nil).WithAuthToken(rawToken)

	r.cache[installationID] = cachedEntry{
		client: client,
		token:  rawToken,
		expiry: tok.GetExpiresAt().Time.Add(-5 * time.Minute), // refresh 5min early
	}

	return client, rawToken, nil
}

// jwtTransport is a minimal http.RoundTripper that injects a Bearer token.
type jwtTransport struct {
	token string
}

func (t *jwtTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req2 := req.Clone(req.Context())
	req2.Header.Set("Authorization", "Bearer "+t.token)
	req2.Header.Set("Accept", "application/vnd.github+json")
	return http.DefaultTransport.RoundTrip(req2)
}
