package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/ticketevent"
)

func (r *Repository) GetByID(ctx context.Context, id string) (*ticketevent.Event, error) {
	q := `SELECT ` + eventColumns + ` FROM tkt_events WHERE organization_id = $1 AND id = $2`

	e, err := scanEvent(r.pg.Conn(ctx).QueryRowContext(ctx, q, r.org.ID(), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get tkt_event: %w", err)
	}
	return &e, nil
}
