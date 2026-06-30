package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/ticketevent"
)

func (r *Repository) Append(ctx context.Context, e ticketevent.Event) (string, error) {
	const q = `
		INSERT INTO tkt_events
			(organization_id, ticket_id, job_id, kind, status, payload)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`

	payload := e.Payload
	if len(payload) == 0 {
		payload = []byte("{}")
	}

	var jobID any
	if e.JobID != "" {
		jobID = e.JobID
	}

	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx, q,
		r.org.ID(), e.TicketID, jobID, string(e.Kind), string(e.Status), []byte(payload),
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert tkt_event: %w", err)
	}
	return id, nil
}
