package interfaces

import agentloopsvc "naokiagents/service/core/application/services/agentloop"

// AssistantWritesService exposes write/mutating agent-loop tools for the
// organization bound to the resolving scope. Unlike AssistantReadsService it
// needs the acting account id for ownership and audit on the underlying use
// cases.
type AssistantWritesService interface {
	Tools(accountID, threadID string) []agentloopsvc.Tool
	// HelpTools returns the restricted organization-management surface exposed
	// by the help-only Rosvelt Assistant.
	HelpTools(accountID, threadID string) []agentloopsvc.Tool
	InteractionTools(accountID string) []agentloopsvc.Tool
	// TicketTools returns the ticket-scoped mutating tools used by agentic
	// chat: transition (status moves) and update (reassign, priority, edits).
	TicketTools(accountID string) []agentloopsvc.Tool
	// SessionTools returns the authoring surface of an interactive session:
	// its own ticket and tickets in its own project. The scope confines every
	// ticket write to the session's project.
	SessionTools(accountID string, scope SessionToolScope) []agentloopsvc.Tool
	// MCPTools returns the organization MCP catalog surface: list, configure,
	// delete, link, unlink and connect. Chat gets it inside Tools; session and
	// agentic ask for it on its own because their base surfaces are narrower.
	MCPTools(accountID string) []agentloopsvc.Tool
	// GitHubTools returns the hosted-VCS connection surface: connect and the
	// installation/repository listings behind it.
	GitHubTools(accountID string) []agentloopsvc.Tool
}

// SessionToolScope names the interactive ticket a session runs on and the
// project that ticket belongs to. Session ticket tools default to TicketID when
// the model omits an id, and refuse ids outside ProjectID.
type SessionToolScope struct {
	TicketID  string
	ProjectID string
}
