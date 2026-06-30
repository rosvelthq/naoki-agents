package interfaces

import agentloopsvc "naokiagents/service/core/application/services/agentloop"

// AssistantPlanService exposes planning agent-loop tools (backlog, user stories,
// routes) for the organization bound to the resolving scope plus the acting
// account. Used by the chat "planning" mode.
type AssistantPlanService interface {
	Tools(accountID string) []agentloopsvc.Tool
}
