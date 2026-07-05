package list

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	TicketID  string
	ProjectID string
	Offset    int
	Limit     int
}
