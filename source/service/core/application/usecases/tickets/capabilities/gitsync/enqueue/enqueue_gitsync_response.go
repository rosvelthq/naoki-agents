package enqueue

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	JobID    string
	TicketID string
	JobKind  string
}
