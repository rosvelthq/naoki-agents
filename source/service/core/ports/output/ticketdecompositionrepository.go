package output

import (
	"context"

	"naokiagents/service/core/domain/ticketdecomposition"
)

// TicketDecompositionRepository persists the append-only decomposition
// log. Each row is the structured outcome of one DECOMPOSITION run for a
// parent ticket. The table is owned by the ticket aggregate, so
// `SourceRef` is opaque — `jobs.id` is not referenced as a foreign key.
type TicketDecompositionRepository interface {
	// Create inserts one decomposition row, returning the assigned UUID.
	Create(ctx context.Context, a ticketdecomposition.Attempt) (string, error)

	// GetLatestForParent returns the most recent decomposition Attempt
	// for the given parent ticket, or nil if none exists.
	GetLatestForParent(ctx context.Context, parentTicketID string) (*ticketdecomposition.Attempt, error)
}
