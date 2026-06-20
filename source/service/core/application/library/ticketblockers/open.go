package ticketblockers

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// HasOpenBlockers reports whether ticketID has BLOCKED_BY relations pointing
// to tickets that are not DONE.
func HasOpenBlockers(ctx context.Context, tickets output.TicketRepository, ticketID string) (bool, error) {
	if ticketID == "" {
		return false, fmt.Errorf("ticket_id is required")
	}
	rels, err := tickets.ListBlockers(ctx, ticketID)
	if err != nil {
		return false, fmt.Errorf("list blockers: %w", err)
	}
	if len(rels) == 0 {
		return false, nil
	}
	for _, rel := range rels {
		blocker, err := tickets.GetByID(ctx, rel.ToTicketID)
		if err != nil {
			return false, fmt.Errorf("get blocker %s: %w", rel.ToTicketID, err)
		}
		if blocker == nil || blocker.Status != ticket.StatusDone {
			return true, nil
		}
	}
	return false, nil
}
