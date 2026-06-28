package interfaces

import agentloopsvc "naokiagents/service/core/application/services/agentloop"

// AssistantPlanService exposes planning agent-loop tools (backlog, user stories,
// routes) scoped to one organization and acting account per call. Used by the
// chat "planning" mode.
type AssistantPlanService interface {
	Tools(organizationID, accountID string) []agentloopsvc.Tool
}
