// Package slack holds the domain model for per-organization Slack connections.
//
// A Slack integration is the org-scoped credential that lets Naoki deliver
// outbound ticket notifications to a customer's own Slack workspace. Unlike VCS
// user identities (which are per Naoki account), a Slack integration is bound to
// an organization: any org member with the right permission connects the org's
// Slack once, and every outbound notification for that org's tickets is fanned
// out to the connected channel.
package slack

import "time"

// Integration is an organization's connected Slack incoming webhook.
//
// The webhook URL is obtained through Slack OAuth v2 with the `incoming-webhook`
// scope: Slack returns a URL bound to the exact channel the user selected during
// consent. It is sensitive (a bearer capability to post to that channel) and is
// never returned by any endpoint nor written to logs.
type Integration struct {
	ID             string
	OrganizationID string
	TeamID         string // Slack workspace (team) id, e.g. "T0123"
	TeamName       string // Slack workspace name (audit / UI only)
	ChannelID      string // channel the webhook posts to, e.g. "C0123"
	ChannelName    string // channel name (audit / UI only), e.g. "#naoki"
	WebhookURL     string // incoming webhook URL (sensitive)
	ConfiguredBy   string // Naoki account id that connected it (audit / UI only)
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Connected reports whether the integration carries a usable webhook.
func (i *Integration) Connected() bool {
	return i != nil && i.WebhookURL != ""
}
