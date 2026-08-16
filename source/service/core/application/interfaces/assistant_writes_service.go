package interfaces

import agentloopsvc "naokiagents/service/core/application/services/agentloop"

// AssistantWritesService exposes write/mutating agent-loop tools for the
// organization bound to the resolving scope. Unlike AssistantReadsService it
// needs the acting account id for ownership and audit on the underlying use
// cases.
type AssistantWritesService interface {
	Tools(accountID string) []agentloopsvc.Tool
	InteractionTools(accountID string) []agentloopsvc.Tool
	// TicketTools returns the ticket-scoped mutating tools used by agentic
	// chat: transition (status moves) and update (reassign, priority, edits).
	TicketTools(accountID string) []agentloopsvc.Tool
	// SessionTools returns the authoring surface of an interactive session:
	// its own ticket, tickets in its own project, and the organization agent
	// and skill catalog. The scope confines every ticket write to the session's
	// project — org resources stay confined by the resolving scope itself.
	SessionTools(accountID string, scope SessionToolScope) []agentloopsvc.Tool
}

// SessionToolScope names the interactive ticket a session runs on and the
// project that ticket belongs to. Session ticket tools default to TicketID when
// the model omits an id, and refuse ids outside ProjectID.
type SessionToolScope struct {
	TicketID  string
	ProjectID string
}
