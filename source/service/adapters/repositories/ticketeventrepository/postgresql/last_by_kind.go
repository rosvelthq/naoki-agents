package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/ticketevent"
)

func (r *Repository) LastByKind(ctx context.Context, ticketID string, kind ticketevent.Kind) (*ticketevent.Event, error) {
	q := `
		SELECT ` + eventColumns + `
		FROM tkt_events
		WHERE ticket_id = $1 AND kind = $2
		ORDER BY created_at DESC
		LIMIT 1`

	e, err := scanEvent(r.pg.Conn(ctx).QueryRowContext(ctx, q, ticketID, string(kind)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("last by kind: %w", err)
	}
	return &e, nil
}
