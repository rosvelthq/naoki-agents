package delete

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID string
	TicketID  string
	InboundID string
}
