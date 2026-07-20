package interfaces

import agentloopsvc "naokiagents/service/core/application/services/agentloop"

// AssistantPlanService exposes planning agent-loop tools (design style, backlog,
// and the single canonical full-product creator naoki_create_project_from_plan)
// for the organization bound to the resolving scope plus the acting account.
type AssistantPlanService interface {
	Tools(accountID string) []agentloopsvc.Tool
}
