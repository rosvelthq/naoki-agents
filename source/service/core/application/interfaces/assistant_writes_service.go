package interfaces

import agentloopsvc "naokiagents/service/core/application/services/agentloop"

// AssistantWritesService exposes write/mutating agent-loop tools scoped to one
// organization and acting account per call. Unlike AssistantReadsService it
// needs the account id for ownership and audit on the underlying use cases.
type AssistantWritesService interface {
	Tools(organizationID, accountID string) []agentloopsvc.Tool
	InteractionTools(organizationID, accountID string) []agentloopsvc.Tool
}
