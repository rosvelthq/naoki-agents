package start

import "naokiagents/service/core/application/interfaces"

// Command initiates the Slack OAuth (incoming-webhook) flow. UserID is the
// currently-authenticated Naoki account; OrganizationID is the organization the
// webhook will be bound to — Slack is connected per organization.
type Command struct {
	interfaces.UseCaseBaseCommand
	UserID         string
	OrganizationID string
}
