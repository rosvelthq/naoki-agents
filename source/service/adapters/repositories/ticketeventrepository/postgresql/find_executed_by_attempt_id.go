package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/ticketevent"
)

// FindExecutedByAttemptID returns the EXECUTED row for ticketID+attemptID, or (nil, nil).
func (r *Repository) FindExecutedByAttemptID(ctx context.Context, ticketID, attemptID string) (*ticketevent.Event, error) {
	const q = `
		SELECT id, ticket_id, kind, status, payload, created_at
		FROM tkt_events
		WHERE ticket_id = $1
		  AND kind = $2
		  AND payload->'attempt'->>'ID' = $3
		ORDER BY created_at DESC
		LIMIT 1`

	var e ticketevent.Event
	var kindStr, statusStr string
	var payload []byte
	err := r.pg.Conn(ctx).QueryRowContext(ctx, q, ticketID, string(ticketevent.KindExecuted), attemptID).
		Scan(&e.ID, &e.TicketID, &kindStr, &statusStr, &payload, &e.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find executed by attempt id: %w", err)
	}
	e.Kind = ticketevent.Kind(kindStr)
	e.Status = ticketevent.Status(statusStr)
	e.Payload = payload
	return &e, nil
}
