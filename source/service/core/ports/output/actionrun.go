package output

import (
	"context"

	"naokiagents/service/core/domain/actionrun"
)

// ActionRunRepository persists nk_action_runs ledger rows.
type ActionRunRepository interface {
	Create(ctx context.Context, run actionrun.Run) (*actionrun.Run, error)
	GetByID(ctx context.Context, id string) (*actionrun.Run, error)
	Update(ctx context.Context, run actionrun.Run) error
	GetByOccurrence(ctx context.Context, ticketID string, actionKind actionrun.ActionKind, occurrenceKey string) (*actionrun.Run, error)
	// ListByProject returns action runs for a project (newest first) plus total count.
	ListByProject(ctx context.Context, projectID string, offset, limit int) ([]actionrun.Run, int, error)
}
