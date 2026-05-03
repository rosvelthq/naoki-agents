package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/domain/ticketexecution"
)

func (r *Repository) GetLatestForTicket(ctx context.Context, ticketID string) (*ticketexecution.Attempt, error) {
	const q = `SELECT ` + cols + `
		FROM ticket_executions
		WHERE ticket_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT 1`

	var (
		a             ticketexecution.Attempt
		status        string
		stoppedReason sql.NullString
		completedAt   sql.NullTime
	)
	err := r.pg.Conn(ctx).QueryRowContext(ctx, q, ticketID).Scan(
		&a.ID, &a.TicketID, &a.JobID, &status,
		&a.IterationCount, &a.TokensUsed, &a.CostUSD, &stoppedReason,
		&a.StartedAt, &completedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query ticket_execution: %w", err)
	}
	a.Status = ticketexecution.Status(status)
	if stoppedReason.Valid {
		a.StoppedReason = ticketexecution.StoppedReason(stoppedReason.String)
	}
	if completedAt.Valid {
		t := completedAt.Time
		a.CompletedAt = &t
	}
	return &a, nil
}

func nullTime(t time.Time) sql.NullTime {
	if t.IsZero() {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: t, Valid: true}
}

func nullTimePtr(t *time.Time) sql.NullTime {
	if t == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: *t, Valid: true}
}
