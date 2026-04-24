package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/job"
)

// ListByTicketID returns every job whose payload.tickets array contains
// ticketID, newest first. The JSONB `?` operator matches scalar strings
// inside a JSON array — see the plan-02 payload schema where tickets is
// `["uuid", ...]`.
func (r *Repository) ListByTicketID(ctx context.Context, ticketID string) ([]job.Job, error) {
	const listSQL = `
		SELECT ` + jobColumns + `
		FROM jobs
		WHERE payload -> 'tickets' ? $1
		ORDER BY created_at DESC`

	rows, err := r.pg.Conn(ctx).QueryContext(ctx, listSQL, ticketID)
	if err != nil {
		return nil, fmt.Errorf("list jobs by ticket: %w", err)
	}
	defer rows.Close()

	var out []job.Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list jobs by ticket: rows: %w", err)
	}
	return out, nil
}
