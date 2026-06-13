package create

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	TicketID       string
	Type           string
}
