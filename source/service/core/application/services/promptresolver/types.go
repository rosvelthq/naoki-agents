package promptresolver

import (
	execprompt "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
	"naokiagents/service/core/domain/ticket"
)

type Input struct {
	AgentID     string
	ProjectID   string
	RepoLinkIDs []string
	JobKind     string

	// ToolNames are the tools actually mounted for this turn. System skills
	// attach off it, so a caller that resolves the prompt before building its
	// tools will silently get none of them.
	ToolNames []string

	Ticket            *ticket.Ticket
	EvaluationSummary string
	Workspaces        []execprompt.WorkspaceCatalogEntry
}
