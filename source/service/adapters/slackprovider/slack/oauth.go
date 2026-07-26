// Package slack implements the Slack OAuth v2 client for the incoming-webhook
// flow. It is deliberately isolated from any other Slack usage (there is none
// today): its only job is to turn a consent `code` into a channel-bound webhook.
package slack

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	domslack "naokiagents/service/core/domain/slack"
	"naokiagents/service/core/ports/output"
)

var _ output.SlackOAuthClient = (*OAuthClient)(nil)

const (
	authorizeEndpoint = "https://slack.com/oauth/v2/authorize"
	accessEndpoint    = "https://slack.com/api/oauth.v2.access"
	// incomingWebhookScope is the only bot scope we request: it makes Slack show
	// the channel picker during consent and return a webhook bound to it.
	incomingWebhookScope = "incoming-webhook"
)

// OAuthConfig is the static config for the Slack OAuth (incoming-webhook) flow.
// RedirectURL must exactly match a Redirect URL registered on the Slack app's
// OAuth & Permissions page.
type OAuthConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

// OAuthClient implements SlackOAuthClient against Slack's OAuth v2 endpoints.
type OAuthClient struct {
	cfg  OAuthConfig
	http *http.Client
}

// NewOAuthClient returns a configured client. httpClient may be nil (falls back
// to a 10s-timeout client) — tests typically pass a stubbed one.
func NewOAuthClient(cfg OAuthConfig, httpClient *http.Client) (*OAuthClient, error) {
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil, errors.New("slack OAuth client_id/client_secret are required")
	}
	if cfg.RedirectURL == "" {
		return nil, errors.New("slack OAuth redirect_url is required")
	}
	c := httpClient
	if c == nil {
		c = &http.Client{Timeout: 10 * time.Second}
	}
	return &OAuthClient{cfg: cfg, http: c}, nil
}

// AuthorizeURL builds the Slack consent URL. `scope` is empty on purpose: the
// incoming-webhook capability is a bot scope, so it goes in `scope`, while
// `user_scope` stays empty.
func (c *OAuthClient) AuthorizeURL(state string) string {
	q := url.Values{}
	q.Set("client_id", c.cfg.ClientID)
	q.Set("scope", incomingWebhookScope)
	q.Set("redirect_uri", c.cfg.RedirectURL)
	q.Set("state", state)
	return authorizeEndpoint + "?" + q.Encode()
}

// ExchangeCode posts to oauth.v2.access and extracts the incoming webhook Slack
// bound to the channel the user picked during consent.
func (c *OAuthClient) ExchangeCode(ctx context.Context, code string) (*output.SlackOAuthResult, error) {
	if code == "" {
		return nil, fmt.Errorf("%w: oauth code is required", domslack.ErrOAuthExchange)
	}
	form := url.Values{}
	form.Set("client_id", c.cfg.ClientID)
	form.Set("client_secret", c.cfg.ClientSecret)
	form.Set("code", code)
	form.Set("redirect_uri", c.cfg.RedirectURL)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, accessEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("build token request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", domslack.ErrOAuthExchange, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read token response: %w", err)
	}

	var payload struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
		Scope string `json:"scope"`
		Team  struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"team"`
		IncomingWebhook struct {
			Channel   string `json:"channel"`
			ChannelID string `json:"channel_id"`
			URL       string `json:"url"`
		} `json:"incoming_webhook"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("parse token response: %w", err)
	}
	if !payload.OK {
		reason := payload.Error
		if reason == "" {
			reason = "unknown_error"
		}
		return nil, fmt.Errorf("%w: %s", domslack.ErrOAuthExchange, reason)
	}
	if payload.IncomingWebhook.URL == "" || payload.Team.ID == "" {
		return nil, fmt.Errorf("%w: response missing webhook url or team", domslack.ErrOAuthExchange)
	}

	return &output.SlackOAuthResult{
		TeamID:      payload.Team.ID,
		TeamName:    payload.Team.Name,
		ChannelID:   payload.IncomingWebhook.ChannelID,
		ChannelName: payload.IncomingWebhook.Channel,
		WebhookURL:  payload.IncomingWebhook.URL,
		Scopes:      splitScopes(payload.Scope),
	}, nil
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
