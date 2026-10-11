package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

var _ output.VCSUserOAuthClient = (*UserOAuthClient)(nil)

// UserOAuthConfig is the static config for the GitHub OAuth (user) flow.
// RedirectURL must exactly match the value registered on the GitHub App's
// "Callback URL". Scope is a space-separated list — keep minimal per plan 07.
type UserOAuthConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
	Scope        string // e.g. "read:user"; GitHub App OAuth gates repo access
}

// UserOAuthClient implements VCSUserOAuthClient against GitHub. It is
// deliberately independent of the installation-token Registry: user OAuth
// and App-JWT flows have different identities, different secrets, and
// different audit trails (plan 07).
type UserOAuthClient struct {
	cfg  UserOAuthConfig
	http *http.Client
}

// NewUserOAuthClient returns a configured client. httpClient may be nil
// (falls back to http.DefaultClient) — tests typically pass a stubbed one.
func NewUserOAuthClient(cfg UserOAuthConfig, httpClient *http.Client) (*UserOAuthClient, error) {
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil, errors.New("github OAuth client_id/client_secret are required")
	}
	if cfg.RedirectURL == "" {
		return nil, errors.New("github OAuth redirect_url is required")
	}
	c := httpClient
	if c == nil {
		c = &http.Client{Timeout: 10 * time.Second}
	}
	return &UserOAuthClient{cfg: cfg, http: c}, nil
}

// AuthorizeURL builds https://github.com/login/oauth/authorize with state.
func (c *UserOAuthClient) AuthorizeURL(state string) string {
	q := url.Values{}
	q.Set("client_id", c.cfg.ClientID)
	q.Set("redirect_uri", c.cfg.RedirectURL)
	if c.cfg.Scope != "" {
		q.Set("scope", c.cfg.Scope)
	}
	q.Set("state", state)
	return "https://github.com/login/oauth/authorize?" + q.Encode()
}

// ExchangeCode posts to /login/oauth/access_token and then hits GET /user to
// resolve the identity. Identity fields must come from the provider, never
// from the client.
func (c *UserOAuthClient) ExchangeCode(ctx context.Context, code string) (*output.OAuthTokenResult, error) {
	if code == "" {
		return nil, errors.New("oauth code is required")
	}
	form := url.Values{}
	form.Set("code", code)
	form.Set("redirect_uri", c.cfg.RedirectURL)
	res, err := c.requestToken(ctx, form)
	if err != nil {
		return nil, err
	}

	user, err := c.fetchUser(ctx, res.AccessToken)
	if err != nil {
		return nil, err
	}
	res.ProviderUserID = user.ID
	res.Login = user.Login
	return res, nil
}

// RefreshToken posts grant_type=refresh_token to /login/oauth/access_token.
// GitHub answers 200 with an error body for a used, revoked or expired
// refresh token; that maps to ErrVCSUserTokenRejected.
func (c *UserOAuthClient) RefreshToken(ctx context.Context, refreshToken string) (*output.OAuthTokenResult, error) {
	if refreshToken == "" {
		return nil, errors.New("refresh token is required")
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	return c.requestToken(ctx, form)
}

// requestToken calls the token endpoint with the app credentials added to form.
func (c *UserOAuthClient) requestToken(ctx context.Context, form url.Values) (*output.OAuthTokenResult, error) {
	form.Set("client_id", c.cfg.ClientID)
	form.Set("client_secret", c.cfg.ClientSecret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://github.com/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("build token request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	body, err := c.do(req)
	if err != nil {
		return nil, fmt.Errorf("token exchange: %w", err)
	}

	var tok struct {
		AccessToken           string `json:"access_token"`
		Scope                 string `json:"scope"`
		TokenType             string `json:"token_type"`
		ExpiresIn             int64  `json:"expires_in"`
		RefreshToken          string `json:"refresh_token"`
		RefreshTokenExpiresIn int64  `json:"refresh_token_expires_in"`
		Error                 string `json:"error"`
		ErrorDescription      string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &tok); err != nil {
		return nil, fmt.Errorf("parse token response: %w", err)
	}
	if tok.Error == "bad_refresh_token" {
		return nil, fmt.Errorf("oauth token error: %s: %w", tok.Error, output.ErrVCSUserTokenRejected)
	}
	if tok.Error != "" {
		return nil, fmt.Errorf("oauth token error: %s", tok.Error)
	}
	if tok.AccessToken == "" {
		return nil, errors.New("oauth token response missing access_token")
	}

	now := time.Now()
	res := &output.OAuthTokenResult{
		AccessToken:  tok.AccessToken,
		Scopes:       splitScopes(tok.Scope),
		RefreshToken: tok.RefreshToken,
	}
	if tok.ExpiresIn > 0 {
		t := now.Add(time.Duration(tok.ExpiresIn) * time.Second)
		res.TokenExpiresAt = &t
	}
	if tok.RefreshTokenExpiresIn > 0 {
		t := now.Add(time.Duration(tok.RefreshTokenExpiresIn) * time.Second)
		res.RefreshTokenExpiresAt = &t
	}
	return res, nil
}

// ListUserInstallations → GET /user/installations (with the user's token).
func (c *UserOAuthClient) ListUserInstallations(ctx context.Context, accessToken string) ([]vcs.Installation, error) {
	u := "https://api.github.com/user/installations?per_page=100"
	body, err := c.getWithToken(ctx, accessToken, u)
	if err != nil {
		return nil, fmt.Errorf("list user installations: %w", err)
	}
	var resp struct {
		Installations []struct {
			ID      int64 `json:"id"`
			Account struct {
				ID    int64  `json:"id"`
				Login string `json:"login"`
				Type  string `json:"type"`
			} `json:"account"`
			SuspendedAt *time.Time `json:"suspended_at"`
		} `json:"installations"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parse installations: %w", err)
	}

	out := make([]vcs.Installation, 0, len(resp.Installations))
	for _, inst := range resp.Installations {
		status := vcs.InstallationStatusActive
		if inst.SuspendedAt != nil && !inst.SuspendedAt.IsZero() {
			status = vcs.InstallationStatusSuspended
		}
		accountType := vcs.AccountTypeUser
		if inst.Account.Type == "Organization" {
			accountType = vcs.AccountTypeOrganization
		}
		out = append(out, vcs.Installation{
			Provider:        vcs.ProviderGitHub,
			InstallationRID: strconv.FormatInt(inst.ID, 10),
			AccountRID:      inst.Account.ID,
			AccountLogin:    inst.Account.Login,
			AccountType:     accountType,
			Status:          status,
		})
	}
	return out, nil
}

const (
	installationReposPerPage  = 100
	maxInstallationRepoPages = 100 // hard cap — 10k repos; avoids unbounded loops
)

// ListInstallationRepositories → GET /user/installations/{id}/repositories.
// Follows GitHub pagination (per_page=100) until a short page or the safety cap.
func (c *UserOAuthClient) ListInstallationRepositories(ctx context.Context, accessToken string, externalInstallationID string) ([]vcs.InstallationRepo, error) {
	if externalInstallationID == "" {
		return nil, errors.New("installation id is required")
	}
	base := "https://api.github.com/user/installations/" + url.PathEscape(externalInstallationID) + "/repositories"
	var out []vcs.InstallationRepo
	for page := 1; page <= maxInstallationRepoPages; page++ {
		u := base + "?per_page=" + strconv.Itoa(installationReposPerPage) + "&page=" + strconv.Itoa(page)
		body, err := c.getWithToken(ctx, accessToken, u)
		if err != nil {
			return nil, fmt.Errorf("list installation repositories: %w", err)
		}
		var resp struct {
			Repositories []struct {
				ID            int64  `json:"id"`
				FullName      string `json:"full_name"`
				DefaultBranch string `json:"default_branch"`
				Private       bool   `json:"private"`
				Permissions   struct {
					Admin bool `json:"admin"`
				} `json:"permissions"`
			} `json:"repositories"`
		}
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("parse repositories: %w", err)
		}
		for _, r := range resp.Repositories {
			out = append(out, vcs.InstallationRepo{
				RepoID:        r.ID,
				FullName:      r.FullName,
				DefaultBranch: r.DefaultBranch,
				Private:       r.Private,
				Admin:         r.Permissions.Admin,
			})
		}
		if len(resp.Repositories) < installationReposPerPage {
			break
		}
	}
	return out, nil
}

// ListBranches → GET /repos/{owner}/{repo}/branches.
func (c *UserOAuthClient) ListBranches(ctx context.Context, accessToken, owner, repo string) ([]string, error) {
	if owner == "" || repo == "" {
		return nil, errors.New("owner and repo are required")
	}
	u := "https://api.github.com/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/branches?per_page=100"
	body, err := c.getWithToken(ctx, accessToken, u)
	if err != nil {
		return nil, fmt.Errorf("list branches %s/%s: %w", owner, repo, err)
	}
	var branches []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(body, &branches); err != nil {
		return nil, fmt.Errorf("parse branches: %w", err)
	}
	out := make([]string, 0, len(branches))
	for _, b := range branches {
		out = append(out, b.Name)
	}
	return out, nil
}

type ghUser struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
}

func (c *UserOAuthClient) fetchUser(ctx context.Context, accessToken string) (*ghUser, error) {
	body, err := c.getWithToken(ctx, accessToken, "https://api.github.com/user")
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	var u ghUser
	if err := json.Unmarshal(body, &u); err != nil {
		return nil, fmt.Errorf("parse user: %w", err)
	}
	if u.ID == 0 || u.Login == "" {
		return nil, errors.New("github user response missing id or login")
	}
	return &u, nil
}

func (c *UserOAuthClient) getWithToken(ctx context.Context, accessToken, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	body, err := c.do(req)
	if errors.Is(err, errUnauthorized) {
		return nil, fmt.Errorf("%w: %w", err, output.ErrVCSUserTokenRejected)
	}
	return body, err
}

var errUnauthorized = errors.New("github api: http 401")

func (c *UserOAuthClient) do(req *http.Request) ([]byte, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, errUnauthorized
	}
	if resp.StatusCode >= 400 {
		// Do not echo response bodies verbatim in error strings — the
		// response can include rate-limit headers and debug info a caller
		// might accidentally surface. Callers log details upstream.
		return nil, fmt.Errorf("github api: http %d", resp.StatusCode)
	}
	return body, nil
}

func splitScopes(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}
