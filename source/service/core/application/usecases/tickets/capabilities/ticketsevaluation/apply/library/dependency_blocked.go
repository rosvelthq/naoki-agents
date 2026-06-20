package library

import (
	"context"

	"naokiagents/service/core/application/library/ticketblockers"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// IsDependencyBlocked reports whether dependencyanalyzer already blocked the
// ticket for a peer dependency (WireOnStart / ApplyBlocker). Evaluation apply
// must not overwrite DEPENDENCY with AMBIGUOUS/COMPLEX/UNWORKABLE or enqueue
// execution while peer blockers remain open.
func IsDependencyBlocked(t *ticket.Ticket) bool {
	if t == nil || t.Status != ticket.StatusBlocked || t.Agentic == nil {
		return false
	}
	return *t.Agentic == ticket.AgenticDependency
}

// HasOpenBlockers reports whether execution must wait for BLOCKED_BY peers.
func HasOpenBlockers(ctx context.Context, tickets output.TicketRepository, ticketID string) (bool, error) {
	return ticketblockers.HasOpenBlockers(ctx, tickets, ticketID)
}

// ShouldSkipExecutionEnqueue reports whether evaluation apply must not enqueue execution.
func ShouldSkipExecutionEnqueue(ctx context.Context, tickets output.TicketRepository, t *ticket.Ticket) (bool, error) {
	if IsDependencyBlocked(t) {
		return true, nil
	}
	return HasOpenBlockers(ctx, tickets, t.ID)
}
