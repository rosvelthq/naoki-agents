// Package httpclient is the real [output.MCPOAuthClient]: OAuth 2.1
// discovery (RFC 9728 protected-resource metadata → authorization-server
// metadata), dynamic client registration (RFC 7591), and code/refresh token
// exchange with PKCE and RFC 8707 audience binding.
//
// Security: every discovered URL is attacker-influenced (the MCP server
// controls its metadata), so all requests go through an SSRF-guarded,
// https-only HTTP client; errors are sanitized (host only).
package httpclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"naokiagents/service/core/ports/output"
)

const maxBodyBytes = 256 * 1024

// Client implements output.MCPOAuthClient.
type Client struct {
	http *http.Client
}

var _ output.MCPOAuthClient = (*Client)(nil)

// New builds the client. allowPrivate disables the SSRF private-range denial
// (dev only).
func New(allowPrivate bool) *Client {
	return &Client{http: guardedClient(allowPrivate)}
}

// newWithHTTPClient injects a custom http.Client (tests: TLS fixture trust).
func newWithHTTPClient(hc *http.Client) *Client {
	return &Client{http: hc}
}

// protectedResourceMeta is the subset of RFC 9728 we consume.
type protectedResourceMeta struct {
	Resource             string   `json:"resource"`
	AuthorizationServers []string `json:"authorization_servers"`
}

// asMeta is the subset of authorization-server metadata (RFC 8414) we use.
type asMeta struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	RegistrationEndpoint  string   `json:"registration_endpoint"`
	ScopesSupported       []string `json:"scopes_supported"`
}

func (c *Client) Discover(ctx context.Context, serverURL string) (output.MCPDiscovery, error) {
	if err := requireHTTPS(serverURL); err != nil {
		return output.MCPDiscovery{}, err
	}

	// 1. Protected-resource metadata (RFC 9728) at /.well-known.
	prURL, err := wellKnown(serverURL, "oauth-protected-resource")
	if err != nil {
		return output.MCPDiscovery{}, err
	}
	var pr protectedResourceMeta
	if err := c.getJSON(ctx, prURL, &pr); err != nil {
		return output.MCPDiscovery{}, err
	}
	if len(pr.AuthorizationServers) == 0 {
		return output.MCPDiscovery{}, fmt.Errorf("mcp oauth: no authorization_servers advertised")
	}
	resource := pr.Resource
	if resource == "" {
		resource = canonicalResource(serverURL)
	}

	// 2. Authorization-server metadata (RFC 8414).
	asBase := pr.AuthorizationServers[0]
	if err := requireHTTPS(asBase); err != nil {
		return output.MCPDiscovery{}, err
	}
	asURL, err := wellKnown(asBase, "oauth-authorization-server")
	if err != nil {
		return output.MCPDiscovery{}, err
	}
	var as asMeta
	if err := c.getJSON(ctx, asURL, &as); err != nil {
		return output.MCPDiscovery{}, err
	}
	if err := requireHTTPS(as.AuthorizationEndpoint); err != nil {
		return output.MCPDiscovery{}, fmt.Errorf("authorization_endpoint: %w", err)
	}
	if err := requireHTTPS(as.TokenEndpoint); err != nil {
		return output.MCPDiscovery{}, fmt.Errorf("token_endpoint: %w", err)
	}
	if as.RegistrationEndpoint != "" {
		if err := requireHTTPS(as.RegistrationEndpoint); err != nil {
			return output.MCPDiscovery{}, fmt.Errorf("registration_endpoint: %w", err)
		}
	}

	raw, _ := json.Marshal(as)
	return output.MCPDiscovery{
		Issuer:                as.Issuer,
		AuthorizationEndpoint: as.AuthorizationEndpoint,
		TokenEndpoint:         as.TokenEndpoint,
		RegistrationEndpoint:  as.RegistrationEndpoint,
		Resource:              resource,
		ScopesSupported:       as.ScopesSupported,
		Raw:                   raw,
	}, nil
}

type dcrRequest struct {
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

type dcrResponse struct {
	ClientID string `json:"client_id"`
}

func (c *Client) Register(ctx context.Context, d output.MCPDiscovery, redirectURI string) (string, error) {
	if d.RegistrationEndpoint == "" {
		return "", fmt.Errorf("mcp oauth: server has no registration endpoint")
	}
	body, _ := json.Marshal(dcrRequest{
		ClientName:              "Naoki",
		RedirectURIs:            []string{redirectURI},
		GrantTypes:              []string{"authorization_code", "refresh_token"},
		ResponseTypes:           []string{"code"},
		TokenEndpointAuthMethod: "none", // public client (PKCE)
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.RegistrationEndpoint, strings.NewReader(string(body)))
	if err != nil {
		return "", fmt.Errorf("mcp oauth: build register request")
	}
	req.Header.Set("Content-Type", "application/json")
	var out dcrResponse
	if err := c.doJSON(req, &out); err != nil {
		return "", err
	}
	if out.ClientID == "" {
		return "", fmt.Errorf("mcp oauth: registration returned no client_id")
	}
	return out.ClientID, nil
}

func (c *Client) AuthorizeURL(d output.MCPDiscovery, clientID, state, codeChallenge, redirectURI string) string {
	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("state", state)
	q.Set("code_challenge", codeChallenge)
	q.Set("code_challenge_method", "S256")
	q.Set("resource", d.Resource) // RFC 8707 audience binding
	if len(d.ScopesSupported) > 0 {
		q.Set("scope", strings.Join(d.ScopesSupported, " "))
	}
	sep := "?"
	if strings.Contains(d.AuthorizationEndpoint, "?") {
		sep = "&"
	}
	return d.AuthorizationEndpoint + sep + q.Encode()
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	TokenType    string `json:"token_type"`
}

func (c *Client) ExchangeCode(ctx context.Context, d output.MCPDiscovery, clientID, code, codeVerifier, redirectURI string) (output.MCPOAuthTokens, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("client_id", clientID)
	form.Set("code_verifier", codeVerifier)
	form.Set("resource", d.Resource)
	return c.tokenRequest(ctx, d.TokenEndpoint, form)
}

func (c *Client) Refresh(ctx context.Context, d output.MCPDiscovery, clientID, refreshToken string) (output.MCPOAuthTokens, error) {
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	form.Set("client_id", clientID)
	form.Set("resource", d.Resource)
	return c.tokenRequest(ctx, d.TokenEndpoint, form)
}

func (c *Client) tokenRequest(ctx context.Context, endpoint string, form url.Values) (output.MCPOAuthTokens, error) {
	if err := requireHTTPS(endpoint); err != nil {
		return output.MCPOAuthTokens{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return output.MCPOAuthTokens{}, fmt.Errorf("mcp oauth: build token request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	var tr tokenResponse
	if err := c.doJSON(req, &tr); err != nil {
		return output.MCPOAuthTokens{}, err
	}
	if tr.AccessToken == "" {
		return output.MCPOAuthTokens{}, fmt.Errorf("mcp oauth: token response missing access_token")
	}
	out := output.MCPOAuthTokens{AccessToken: tr.AccessToken, RefreshToken: tr.RefreshToken}
	if tr.ExpiresIn > 0 {
		exp := time.Now().Add(time.Duration(tr.ExpiresIn) * time.Second)
		out.ExpiresAt = &exp
	}
	return out, nil
}

func (c *Client) getJSON(ctx context.Context, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return fmt.Errorf("mcp oauth: build request")
	}
	req.Header.Set("Accept", "application/json")
	return c.doJSON(req, v)
}

func (c *Client) doJSON(req *http.Request, v any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("mcp oauth %s: request failed (%s)", req.Method, sanitizeHost(req.URL))
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("mcp oauth %s (%s): status %d", req.Method, sanitizeHost(req.URL), resp.StatusCode)
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("mcp oauth %s (%s): invalid json response", req.Method, sanitizeHost(req.URL))
	}
	return nil
}

func requireHTTPS(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("mcp oauth: invalid url")
	}
	if u.Scheme != "https" {
		return fmt.Errorf("mcp oauth: url must be https")
	}
	if u.Host == "" {
		return fmt.Errorf("mcp oauth: url missing host")
	}
	return nil
}

// wellKnown builds base's /.well-known/<suffix> URL, preserving base host.
func wellKnown(base, suffix string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil {
		return "", fmt.Errorf("mcp oauth: invalid base url")
	}
	u.Path = "/.well-known/" + suffix
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func canonicalResource(serverURL string) string {
	u, err := url.Parse(strings.TrimSpace(serverURL))
	if err != nil {
		return serverURL
	}
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

func sanitizeHost(u *url.URL) string {
	if u == nil {
		return "unknown"
	}
	return u.Host
}
