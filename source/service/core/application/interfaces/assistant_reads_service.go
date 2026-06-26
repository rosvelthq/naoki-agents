package interfaces

import agentloopsvc "naokiagents/service/core/application/services/agentloop"

// AssistantReadsService exposes read-only agent-loop tools scoped to one organization per call.
type AssistantReadsService interface {
	Tools(organizationID string) []agentloopsvc.Tool
}
