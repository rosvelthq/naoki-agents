package complete

import "naokiagents/service/core/application/interfaces"

// Command finishes the Slack OAuth flow. Code and State come from Slack's
// redirect; AuthenticatedUserID is the bearer-authenticated caller and must
// match the user the signed state was issued to.
type Command struct {
	interfaces.UseCaseBaseCommand
	Code                string
	State               string
	AuthenticatedUserID string
}
