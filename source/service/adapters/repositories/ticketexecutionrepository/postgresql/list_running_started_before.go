package postgresql

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"naokiagents/service/core/domain/ticketexecution"
)

// ListRunningStartedBefore returns RUNNING rows whose started_at is
// older than cutoff. Used by the execution reaper to find attempts
// abandoned by a crashed worker.
func (r *Repository) ListRunningStartedBefore(ctx context.Context, cutoff time.Time) ([]ticketexecution.Attempt, error) {
	const q = `SELECT ` + cols + `
		FROM ticket_executions
		WHERE status = 'RUNNING' AND started_at < $1
		ORDER BY started_at ASC`

	rows, err := r.pg.Conn(ctx).QueryContext(ctx, q, cutoff)
	if err != nil {
		return nil, fmt.Errorf("query ticket_executions: %w", err)
	}
	defer rows.Close()

	var out []ticketexecution.Attempt
	for rows.Next() {
		var (
			a             ticketexecution.Attempt
			status        string
			stoppedReason sql.NullString
			completedAt   sql.NullTime
		)
		if err := rows.Scan(
			&a.ID, &a.TicketID, &a.JobID, &status,
			&a.IterationCount, &a.TokensUsed, &a.CostUSD, &stoppedReason,
			&a.StartedAt, &completedAt,
		); err != nil {
			return nil, fmt.Errorf("scan ticket_execution: %w", err)
		}
		a.Status = ticketexecution.Status(status)
		if stoppedReason.Valid {
			a.StoppedReason = ticketexecution.StoppedReason(stoppedReason.String)
		}
		if completedAt.Valid {
			t := completedAt.Time
			a.CompletedAt = &t
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ticket_executions: %w", err)
	}
	return out, nil
}
