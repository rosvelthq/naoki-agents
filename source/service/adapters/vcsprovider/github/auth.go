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

// repositoryToken returns an installation token restricted to one repository.
// It is the credential that leaves the server inside a clone URL (VM remotes,
// where any script of the repo can read it), so a leak exposes that repository
// only, never every repository the installation reaches nor the token the API
// itself uses. Cached per installation and repository, renewed 5 min early.
func (r *Registry) repositoryToken(ctx context.Context, installationID int64, repo string) (string, error) {
	key := repoTokenKey{installationID: installationID, repo: repo}
	r.mu.RLock()
	entry, ok := r.repoCache[key]
	r.mu.RUnlock()
	if ok && time.Now().Before(entry.expiry) {
		return entry.token, nil
	}

	// Minted outside the lock: git runs constantly (automated and agentic), and a
	// slow or retried mint for one repository must not stall every other one. Two
	// concurrent misses for the same repository just mint two valid tokens.
	tok, err := r.mintRepositoryToken(ctx, installationID, repo)
	if err != nil {
		return "", err
	}
	r.mu.Lock()
	if r.repoCache == nil {
		r.repoCache = make(map[repoTokenKey]repoTokenEntry)
	}
	r.repoCache[key] = repoTokenEntry{token: tok.GetToken(), expiry: tok.GetExpiresAt().Time.Add(-5 * time.Minute)}
	r.mu.Unlock()
	return tok.GetToken(), nil
}

// repoTokenBackoff spaces the retries for a repository GitHub does not yet show
// under the installation (a repository Naoki has just created).
var repoTokenBackoff = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}

func (r *Registry) mintRepositoryToken(ctx context.Context, installationID int64, repo string) (*gh.InstallationToken, error) {
	for attempt := 0; ; attempt++ {
		jwtToken, err := generateJWT(r.cfg.AppID, r.key)
		if err != nil {
			return nil, err
		}
		appClient := gh.NewClient(&http.Client{Transport: &jwtTransport{token: jwtToken}})
		tok, resp, err := appClient.Apps.CreateInstallationToken(ctx, installationID, &gh.InstallationTokenOptions{
			Repositories: []string{repo},
		})
		if err == nil {
			return tok, nil
		}
		notYetVisible := resp != nil && (resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusUnprocessableEntity)
		if !notYetVisible || attempt >= len(repoTokenBackoff) {
			return nil, fmt.Errorf("create repository token for %d/%s: %w", installationID, repo, err)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(repoTokenBackoff[attempt]):
		}
	}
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
