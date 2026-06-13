package promptresolver

import (
	execprompt "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
	"naokiagents/service/core/domain/ticket"
)

type Input struct {
	OrganizationID string
	AgentID        string
	ProjectID      string
	RepoLinkIDs    []string
	JobKind        string

	Ticket            *ticket.Ticket
	EvaluationSummary string
	Workspaces        []execprompt.WorkspaceCatalogEntry
}
