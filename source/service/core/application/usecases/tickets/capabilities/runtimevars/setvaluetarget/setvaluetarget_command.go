package setvaluetarget

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	TicketID    string
	ValueTarget string
}
