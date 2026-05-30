package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/ticketevent"
)

// GetByID returns one tkt_events row by id, or (nil, nil) when missing.
func (r *Repository) GetByID(ctx context.Context, id string) (*ticketevent.Event, error) {
	const q = `
		SELECT id, ticket_id, kind, status, payload, created_at
		FROM tkt_events
		WHERE id = $1`

	var e ticketevent.Event
	var kindStr, statusStr string
	var payload []byte
	err := r.pg.Conn(ctx).QueryRowContext(ctx, q, id).
		Scan(&e.ID, &e.TicketID, &kindStr, &statusStr, &payload, &e.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get tkt_event: %w", err)
	}
	e.Kind = ticketevent.Kind(kindStr)
	e.Status = ticketevent.Status(statusStr)
	e.Payload = payload
	return &e, nil
}
