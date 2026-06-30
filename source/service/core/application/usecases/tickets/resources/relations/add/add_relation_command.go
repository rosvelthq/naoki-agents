package add

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	FromTicketID string
	ToTicketID   string
	Type         string
}
