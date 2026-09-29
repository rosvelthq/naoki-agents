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

// StaticClient is a pre-registered OAuth client for an authorization server
// that does not advertise a registration_endpoint (e.g. Google).
type StaticClient struct {
	// IssuerHost is the AS host, compared case-insensitively to the discovered
	// issuer host (e.g. "accounts.google.com").
	IssuerHost string
	ClientID   string
	// ClientSecret is optional; when set it is sent on token exchange
	// (confidential clients). Public clients leave it empty and rely on PKCE.
	ClientSecret string
}

// Client implements output.MCPOAuthClient.
type Client struct {
	http *http.Client
	// staticByHost maps lowercase issuer host → static client.
	staticByHost map[string]StaticClient
	// secretByClientID maps client_id → secret for token exchange.
	secretByClientID map[string]string
}

var _ output.MCPOAuthClient = (*Client)(nil)

// New builds the client. allowPrivate disables the SSRF private-range denial
// (dev only). staticClients supply pre-registered clients for ASes without DCR.
func New(allowPrivate bool, staticClients ...StaticClient) *Client {
	c := &Client{
		http:             guardedClient(allowPrivate),
		staticByHost:     map[string]StaticClient{},
		secretByClientID: map[string]string{},
	}
	for _, sc := range staticClients {
		host := strings.ToLower(strings.TrimSpace(sc.IssuerHost))
		id := strings.TrimSpace(sc.ClientID)
		if host == "" || id == "" {
			continue
		}
		sc.IssuerHost = host
		sc.ClientID = id
		sc.ClientSecret = strings.TrimSpace(sc.ClientSecret)
		c.staticByHost[host] = sc
		if sc.ClientSecret != "" {
			c.secretByClientID[id] = sc.ClientSecret
		}
	}
	return c
}

// newWithHTTPClient injects a custom http.Client (tests: TLS fixture trust).
func newWithHTTPClient(hc *http.Client, staticClients ...StaticClient) *Client {
	c := New(true, staticClients...)
	c.http = hc
	return c
}

// protectedResourceMeta is the subset of RFC 9728 we consume.
type protectedResourceMeta struct {
	Resource             string   `json:"resource"`
	AuthorizationServers []string `json:"authorization_servers"`
	ScopesSupported      []string `json:"scopes_supported"`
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
	var pr protectedResourceMeta
	if err := c.getJSONFirst(ctx, wellKnownCandidates(serverURL, "oauth-protected-resource"), &pr); err != nil {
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
	var as asMeta
	if err := c.getJSONFirst(ctx, wellKnownCandidates(asBase, "oauth-authorization-server"), &as); err != nil {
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

	scopes := pr.ScopesSupported
	if len(scopes) == 0 {
		scopes = as.ScopesSupported
	}

	raw, _ := json.Marshal(as)
	return output.MCPDiscovery{
		Issuer:                as.Issuer,
		AuthorizationEndpoint: as.AuthorizationEndpoint,
		TokenEndpoint:         as.TokenEndpoint,
		RegistrationEndpoint:  as.RegistrationEndpoint,
		Resource:              resource,
		ScopesSupported:       scopes,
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
		if sc, ok := c.lookupStatic(d.Issuer); ok {
			return sc.ClientID, nil
		}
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
	// Google requires offline access + consent to issue a refresh token.
	if host, err := url.Parse(d.Issuer); err == nil && strings.EqualFold(host.Host, "accounts.google.com") {
		q.Set("access_type", "offline")
		q.Set("prompt", "consent")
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
	c.attachClientSecret(form, clientID)
	return c.tokenRequest(ctx, d.TokenEndpoint, form)
}

func (c *Client) Refresh(ctx context.Context, d output.MCPDiscovery, clientID, refreshToken string) (output.MCPOAuthTokens, error) {
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	form.Set("client_id", clientID)
	form.Set("resource", d.Resource)
	c.attachClientSecret(form, clientID)
	return c.tokenRequest(ctx, d.TokenEndpoint, form)
}

func (c *Client) attachClientSecret(form url.Values, clientID string) {
	if c == nil || clientID == "" {
		return
	}
	if secret := c.secretByClientID[clientID]; secret != "" {
		form.Set("client_secret", secret)
	}
}

func (c *Client) lookupStatic(issuer string) (StaticClient, bool) {
	u, err := url.Parse(strings.TrimSpace(issuer))
	if err != nil || u.Host == "" {
		// Issuer may be host-only in misconfigured metadata.
		host := strings.ToLower(strings.TrimSpace(issuer))
		sc, ok := c.staticByHost[host]
		return sc, ok
	}
	sc, ok := c.staticByHost[strings.ToLower(u.Host)]
	return sc, ok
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

func (c *Client) getJSONFirst(ctx context.Context, urls []string, v any) error {
	var last error
	for _, u := range urls {
		if u == "" {
			continue
		}
		err := c.getJSON(ctx, u, v)
		if err == nil {
			return nil
		}
		last = err
	}
	if last == nil {
		return fmt.Errorf("mcp oauth: no well-known urls")
	}
	return last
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

// wellKnown builds the RFC 8414 / RFC 9728 well-known URL for base.
// When base has a path (e.g. https://host/mcp/v1), it becomes
// https://host/.well-known/<suffix>/mcp/v1 — not a root-only
// /.well-known/<suffix> that drops the path.
func wellKnown(base, suffix string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil {
		return "", fmt.Errorf("mcp oauth: invalid base url")
	}
	path := strings.TrimSuffix(u.Path, "/")
	u.RawQuery = ""
	u.Fragment = ""
	if path == "" {
		u.Path = "/.well-known/" + suffix
	} else {
		u.Path = "/.well-known/" + suffix + path
	}
	return u.String(), nil
}

// wellKnownCandidates returns the RFC insert-path URL first, then the
// path-preserving alternate (https://host/auth/v1/.well-known/<suffix>)
// used by some authorization servers (e.g. Supabase Auth).
func wellKnownCandidates(base, suffix string) []string {
	primary, err := wellKnown(base, suffix)
	if err != nil {
		return nil
	}
	out := []string{primary}
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil {
		return out
	}
	path := strings.TrimSuffix(u.Path, "/")
	if path == "" {
		return out
	}
	u.RawQuery = ""
	u.Fragment = ""
	u.Path = path + "/.well-known/" + suffix
	alt := u.String()
	if alt != primary {
		out = append(out, alt)
	}
	return out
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
