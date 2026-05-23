package helpers

import (
	"naokiagents/service/core/application/services/agentloop"
	execinternal "naokiagents/service/core/application/usecases/tickets/execution/process/helpers/internal"
	"naokiagents/service/core/domain/ticket"
)

type WorkspaceCatalogEntry = execinternal.WorkspaceCatalogEntry

func BuildExecutionConversation(t *ticket.Ticket, evaluationSummary string, workspaces []WorkspaceCatalogEntry) agentloop.Conversation {
	return execinternal.BuildExecutionConversation(t, evaluationSummary, workspaces)
}
