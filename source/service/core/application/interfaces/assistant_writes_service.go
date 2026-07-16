package interfaces

import agentloopsvc "naokiagents/service/core/application/services/agentloop"

// AssistantWritesService exposes write/mutating agent-loop tools for the
// organization bound to the resolving scope. Unlike AssistantReadsService it
// needs the acting account id for ownership and audit on the underlying use
// cases.
type AssistantWritesService interface {
	Tools(accountID string) []agentloopsvc.Tool
	InteractionTools(accountID string) []agentloopsvc.Tool
	// SimpleTools returns the minimal tool set for Simple mode: naoki_ask_user
	// and naoki_list_projects.
	SimpleTools(accountID string) []agentloopsvc.Tool
	// TicketTools returns the ticket-scoped mutating tools used by agentic
	// chat: transition (status moves) and update (reassign, priority, edits).
	TicketTools(accountID string) []agentloopsvc.Tool
}
