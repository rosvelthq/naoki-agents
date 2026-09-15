package enqueue

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	TicketID       string
	OrganizationID string
	BaseBranch     string
	HeadBranch     string
}
