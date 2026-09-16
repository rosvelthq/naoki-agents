// Package httpclient implements the Supabase Management API output port.
package httpclient

import (
	"bytes"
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

	"naokiagents/service/core/domain/supabaseintegration"
	"naokiagents/service/core/ports/output"
)

type Config struct {
	BaseURL      string
	ClientID     string
	ClientSecret string
	RedirectURI  string
	HTTPClient   *http.Client
}

type Client struct {
	baseURL      string
	clientID     string
	clientSecret string
	redirectURI  string
	http         *http.Client
}

var _ output.SupabaseManagementClient = (*Client)(nil)

type Error struct {
	StatusCode  int
	Code        string
	Description string
	RetryAfter  time.Duration
}

func (e *Error) Error() string {
	if e.Code != "" && e.Description != "" {
		return fmt.Sprintf("supabase management api: status %d (%s: %s)", e.StatusCode, e.Code, e.Description)
	}
	if e.Code != "" {
		return fmt.Sprintf("supabase management api: status %d (%s)", e.StatusCode, e.Code)
	}
	return fmt.Sprintf("supabase management api: status %d", e.StatusCode)
}

func (e *Error) HTTPStatusCode() int { return e.StatusCode }

func New(config Config) (*Client, error) {
	if strings.TrimSpace(config.ClientID) == "" || strings.TrimSpace(config.ClientSecret) == "" || strings.TrimSpace(config.RedirectURI) == "" {
		return nil, errors.New("supabase oauth client id, secret, and redirect uri are required")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(config.BaseURL), "/")
	if baseURL == "" {
		baseURL = "https://api.supabase.com"
	}
	if _, err := url.ParseRequestURI(baseURL); err != nil {
		return nil, fmt.Errorf("invalid supabase base url: %w", err)
	}
	httpClient := config.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{baseURL: baseURL, clientID: config.ClientID, clientSecret: config.ClientSecret, redirectURI: config.RedirectURI, http: httpClient}, nil
}

func (c *Client) AuthorizeURL(state, codeChallenge string) string {
	query := url.Values{
		"client_id":             {c.clientID},
		"redirect_uri":          {c.redirectURI},
		"response_type":         {"code"},
		"state":                 {state},
		"code_challenge":        {codeChallenge},
		"code_challenge_method": {"S256"},
	}
	return c.baseURL + "/v1/oauth/authorize?" + query.Encode()
}

func (c *Client) ExchangeCode(ctx context.Context, input output.SupabaseOAuthExchange) (supabaseintegration.TokenSet, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {input.Code},
		"redirect_uri":  {input.RedirectURI},
		"code_verifier": {input.CodeVerifier},
	}
	return c.exchange(ctx, form)
}

func (c *Client) RefreshToken(ctx context.Context, refreshToken string) (supabaseintegration.TokenSet, error) {
	return c.exchange(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}})
}

func (c *Client) exchange(ctx context.Context, form url.Values) (supabaseintegration.TokenSet, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return supabaseintegration.TokenSet{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.SetBasicAuth(c.clientID, c.clientSecret)
	var wire struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		TokenType    string `json:"token_type"`
		Scope        string `json:"scope"`
		ExpiresIn    int64  `json:"expires_in"`
	}
	if err := c.do(req, &wire); err != nil {
		return supabaseintegration.TokenSet{}, err
	}
	if wire.AccessToken == "" {
		return supabaseintegration.TokenSet{}, errors.New("supabase oauth response omitted access_token")
	}
	return supabaseintegration.TokenSet{
		AccessToken: wire.AccessToken, RefreshToken: wire.RefreshToken,
		TokenType: wire.TokenType, Scope: wire.Scope, ExpiresIn: time.Duration(wire.ExpiresIn) * time.Second,
	}, nil
}

func (c *Client) ListOrganizations(ctx context.Context, accessToken string) ([]supabaseintegration.RemoteOrganization, error) {
	var out []supabaseintegration.RemoteOrganization
	err := c.get(ctx, accessToken, "/v1/organizations", &out)
	return out, err
}

func (c *Client) ListProjects(ctx context.Context, accessToken string) ([]supabaseintegration.RemoteProject, error) {
	var out []supabaseintegration.RemoteProject
	err := c.get(ctx, accessToken, "/v1/projects", &out)
	return out, err
}

func (c *Client) CreateProject(ctx context.Context, accessToken string, input output.SupabaseCreateProjectInput) (supabaseintegration.RemoteProject, error) {
	body := map[string]string{"organization_id": input.OrganizationID, "name": input.Name, "region": input.Region, "db_pass": input.DatabasePassword}
	var out supabaseintegration.RemoteProject
	err := c.jsonRequest(ctx, http.MethodPost, accessToken, "/v1/projects", body, &out)
	return out, err
}

func (c *Client) CreateBranch(ctx context.Context, accessToken, projectRef, branchName string) (supabaseintegration.Branch, error) {
	var out supabaseintegration.Branch
	path := "/v1/projects/" + url.PathEscape(projectRef) + "/branches"
	err := c.jsonRequest(ctx, http.MethodPost, accessToken, path, map[string]any{"branch_name": branchName, "persistent": false, "with_data": true}, &out)
	return out, err
}

func (c *Client) GetBranch(ctx context.Context, accessToken, projectRef, branchName string) (supabaseintegration.Branch, error) {
	var out supabaseintegration.Branch
	path := "/v1/projects/" + url.PathEscape(projectRef) + "/branches/" + url.PathEscape(branchName)
	err := c.get(ctx, accessToken, path, &out)
	return out, err
}

func (c *Client) DeleteBranch(ctx context.Context, accessToken, branchIDOrRef string) error {
	return c.jsonRequest(ctx, http.MethodDelete, accessToken, "/v1/branches/"+url.PathEscape(branchIDOrRef), nil, nil)
}

func (c *Client) GetBranchConfig(ctx context.Context, accessToken, branchIDOrRef string) (supabaseintegration.BranchConfig, error) {
	var out supabaseintegration.BranchConfig
	err := c.get(ctx, accessToken, "/v1/branches/"+url.PathEscape(branchIDOrRef), &out)
	return out, err
}

func (c *Client) ApplyMigration(ctx context.Context, accessToken, projectRef, name, query string) error {
	path := "/v1/projects/" + url.PathEscape(projectRef) + "/database/migrations"
	body := map[string]any{"query": query}
	if strings.TrimSpace(name) != "" {
		body["name"] = strings.TrimSpace(name)
	}
	return c.jsonRequest(ctx, http.MethodPost, accessToken, path, body, nil)
}

func (c *Client) ListMigrations(ctx context.Context, accessToken, projectRef string) ([]supabaseintegration.AppliedMigration, error) {
	var out []supabaseintegration.AppliedMigration
	path := "/v1/projects/" + url.PathEscape(projectRef) + "/database/migrations"
	err := c.get(ctx, accessToken, path, &out)
	return out, err
}

func (c *Client) ExecuteSQL(ctx context.Context, accessToken, projectRef, query string) error {
	path := "/v1/projects/" + url.PathEscape(projectRef) + "/database/query"
	return c.jsonRequest(ctx, http.MethodPost, accessToken, path, map[string]any{"query": query}, nil)
}

func (c *Client) ListAPIKeys(ctx context.Context, accessToken, environmentRef string) ([]supabaseintegration.APIKey, error) {
	var out []supabaseintegration.APIKey
	path := "/v1/projects/" + url.PathEscape(environmentRef) + "/api-keys?reveal=true"
	err := c.get(ctx, accessToken, path, &out)
	return out, err
}

func (c *Client) GetProjectConfig(ctx context.Context, accessToken, projectRef, path string) (map[string]any, error) {
	var raw any
	if err := c.get(ctx, accessToken, projectConfigPath(projectRef, path), &raw); err != nil {
		return nil, err
	}
	switch v := raw.(type) {
	case map[string]any:
		return v, nil
	case []any:
		// Pooler occasionally returns a one-element array.
		if len(v) == 0 {
			return map[string]any{}, nil
		}
		first, ok := v[0].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("supabase project config %s: unexpected array element type %T", path, v[0])
		}
		return first, nil
	case nil:
		return map[string]any{}, nil
	default:
		return nil, fmt.Errorf("supabase project config %s: unexpected type %T", path, raw)
	}
}

func (c *Client) UpdateProjectConfig(ctx context.Context, accessToken, method, projectRef, path string, body map[string]any) error {
	if len(body) == 0 {
		return nil
	}
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		method = http.MethodPatch
	}
	return c.jsonRequest(ctx, method, accessToken, projectConfigPath(projectRef, path), body, nil)
}

func projectConfigPath(projectRef, path string) string {
	path = "/" + strings.TrimLeft(strings.TrimSpace(path), "/")
	return "/v1/projects/" + url.PathEscape(projectRef) + path
}

func (c *Client) get(ctx context.Context, accessToken, path string, out any) error {
	return c.jsonRequest(ctx, http.MethodGet, accessToken, path, nil, out)
}

func (c *Client) jsonRequest(ctx context.Context, method, accessToken, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	return c.do(req, out)
}

func (c *Client) do(req *http.Request, out any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("supabase management request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := &Error{StatusCode: resp.StatusCode}
		var wire struct {
			Code             string `json:"code"`
			Error            string `json:"error"`
			ErrorDescription string `json:"error_description"`
			Message          string `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&wire)
		apiErr.Code = wire.Code
		if apiErr.Code == "" {
			apiErr.Code = wire.Error
		}
		apiErr.Description = wire.ErrorDescription
		if apiErr.Description == "" {
			apiErr.Description = wire.Message
		}
		if seconds, parseErr := strconv.Atoi(resp.Header.Get("Retry-After")); parseErr == nil {
			apiErr.RetryAfter = time.Duration(seconds) * time.Second
		}
		return apiErr
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out); err != nil {
		return fmt.Errorf("decode supabase management response: %w", err)
	}
	return nil
}
