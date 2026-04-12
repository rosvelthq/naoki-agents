package add

import "naokiagents/service/core/domain/ticket"

type Response struct {
	ID              string
	DecomposedEvent *ticket.TicketDecomposed // nil unless a CHILD_OF relation was added
}
