package interfaces

import agentloopsvc "naokiagents/service/core/application/services/agentloop"

// AssistantStatusService exposes naoki_status: where the organization's work
// stands for one person (their own, or the team's). Read-only.
type AssistantStatusService interface {
	Tools(accountID, organizationID string) []agentloopsvc.Tool
}
