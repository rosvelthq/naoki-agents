package setvaluetarget

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	TicketID    string
	ValueTarget string
}
