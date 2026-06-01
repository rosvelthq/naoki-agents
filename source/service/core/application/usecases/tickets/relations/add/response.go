package add

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/ticket"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	ID              string
	DecomposedEvent *ticket.TicketDecomposed // nil unless a CHILD_OF relation was added
}
