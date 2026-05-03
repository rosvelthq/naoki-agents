package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/ticketexecution"
)

// Update writes the terminal-status fields back onto a row created by
// Create. The row is matched by ID. All mutable columns are written
// every call — callers pass the full Attempt they want persisted.
func (r *Repository) Update(ctx context.Context, a ticketexecution.Attempt) error {
	const q = `
		UPDATE ticket_executions
		SET status          = $2,
		    iteration_count = $3,
		    tokens_used     = $4,
		    cost_usd        = $5,
		    stopped_reason  = $6,
		    completed_at    = $7
		WHERE id = $1`

	res, err := r.pg.Conn(ctx).ExecContext(ctx, q,
		a.ID, string(a.Status),
		a.IterationCount, a.TokensUsed, a.CostUSD,
		nullStr(string(a.StoppedReason)),
		nullTimePtr(a.CompletedAt),
	)
	if err != nil {
		return fmt.Errorf("update ticket_execution: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update ticket_execution rows: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("update ticket_execution: id %q not found", a.ID)
	}
	return nil
}
