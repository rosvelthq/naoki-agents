package postgresql

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/service/core/domain/ticketexecution"
)

// Create inserts the initial RUNNING row. Process calls this before
// starting the agent loop so a row exists if the worker crashes; apply
// (or the reaper) flips it to a terminal status via Update.
func (r *Repository) Create(ctx context.Context, a ticketexecution.Attempt) (string, error) {
	const q = `
		INSERT INTO ticket_executions
			(ticket_id, job_id, status, iteration_count, tokens_used, cost_usd,
			 stopped_reason, started_at, completed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, COALESCE($8, now()), $9)
		RETURNING id`

	status := a.Status
	if status == "" {
		status = ticketexecution.StatusRunning
	}

	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx, q,
		a.TicketID, a.JobID, string(status),
		a.IterationCount, a.TokensUsed, a.CostUSD,
		nullStr(string(a.StoppedReason)),
		nullTime(a.StartedAt), nullTimePtr(a.CompletedAt),
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert ticket_execution: %w", err)
	}
	return id, nil
}

func nullStr(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

func nullInt(p *int) sql.NullInt64 {
	if p == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*p), Valid: true}
}
