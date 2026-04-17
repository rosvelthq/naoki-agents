package add

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	FromTicketID   string
	ToTicketID     string
	Type           string
}
