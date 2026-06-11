package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/ticketevent"
)

func (r *Repository) FindExecutedByAttemptID(ctx context.Context, ticketID, attemptID string) (*ticketevent.Event, error) {
	q := `
		SELECT ` + eventColumns + `
		FROM tkt_events
		WHERE ticket_id = $1
		  AND kind = $2
		  AND payload->>'attempt_id' = $3
		ORDER BY created_at DESC
		LIMIT 1`

	e, err := scanEvent(r.pg.Conn(ctx).QueryRowContext(ctx, q, ticketID, string(ticketevent.KindExecuted), attemptID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find executed by attempt id: %w", err)
	}
	return &e, nil
}
