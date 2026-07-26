package integrations

// StartSlackOAuthRequest carries the organization context from which the user
// initiated the connect — Slack is bound per organization.
type StartSlackOAuthRequest struct {
	OrganizationID string `json:"organization_id"`
}

type StartSlackOAuthResponse struct {
	RedirectURL string `json:"redirect_url"`
}

// CompleteSlackOAuthRequest is POSTed by the frontend callback page after Slack
// redirects the browser back to it. The bearer token proves the caller is the
// same Naoki user; the signed state proves the code belongs to the flow that
// user started for that organization.
type CompleteSlackOAuthRequest struct {
	Code  string `json:"code"`
	State string `json:"state"`
}

type CompleteSlackOAuthResponse struct {
	Status         string `json:"status"`
	TeamName       string `json:"team_name"`
	ChannelName    string `json:"channel_name"`
	OrganizationID string `json:"organization_id"`
}

// SlackStatusResponse reports whether the organization has connected Slack and,
// if so, where notifications land. The webhook URL is never returned.
type SlackStatusResponse struct {
	Connected   bool   `json:"connected"`
	TeamName    string `json:"team_name"`
	ChannelName string `json:"channel_name"`
}
