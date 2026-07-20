package systemthread

import (
	"context"

	"naokiagents/service/core/application/library/ticketthreads"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// FindOrCreate returns the SYSTEM thread for ticketID, creating one when missing (D-THR-10).
func FindOrCreate(ctx context.Context, tickets output.TicketRepository, ticketID string) (ticket.Thread, error) {
	return ticketthreads.FindOrCreateSystem(ctx, tickets, ticketID)
}
