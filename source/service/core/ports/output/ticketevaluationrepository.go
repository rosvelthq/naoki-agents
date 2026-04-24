package output

import (
	"context"

	"naokiagents/service/core/domain/ticket"
)

// TicketEvaluationRepository persists the append-only ticket evaluation
// log. Each row is the structured outcome of one evaluation (or human
// override) for a ticket. The table is owned by the ticket aggregate, so
// `SourceRef` is opaque — `jobs.id` is not referenced as a foreign key.
type TicketEvaluationRepository interface {
	// Create inserts one evaluation row, returning the assigned UUID.
	Create(ctx context.Context, e ticket.Evaluation) (string, error)

	// GetByID returns the evaluation by row id, or nil if not found.
	// Used by downstream EXECUTION / DECOMPOSITION workers to load the
	// summary referenced from their job payloads.
	GetByID(ctx context.Context, id string) (*ticket.Evaluation, error)
}
