package output

import "context"

// SlackOAuthResult is the outcome of exchanging an OAuth `code` with Slack.
// All fields come from Slack's oauth.v2.access response, never from the client.
// The webhook URL is the capability we persist; the rest is audit / UI context.
type SlackOAuthResult struct {
	TeamID      string
	TeamName    string
	ChannelID   string
	ChannelName string
	WebhookURL  string
	Scopes      []string
}

// SlackOAuthClient drives the Slack OAuth v2 flow for the `incoming-webhook`
// scope. AuthorizeURL builds the consent URL (embedding client_id, redirect_uri,
// scope, and the signed state); ExchangeCode swaps the returned code for a
// channel-bound incoming webhook. Implementations must reject incomplete
// exchanges (missing webhook URL or team).
type SlackOAuthClient interface {
	AuthorizeURL(state string) string
	ExchangeCode(ctx context.Context, code string) (*SlackOAuthResult, error)
}
