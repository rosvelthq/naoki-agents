package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/tickettracker"
)

func (r *Repository) GetByID(ctx context.Context, id string) (*tickettracker.TicketTracker, error) {
	var t tickettracker.TicketTracker
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, organization_id, name, alias, integration, created_at, updated_at
		 FROM ticket_trackers
		 WHERE id = $1`,
		id,
	).Scan(&t.ID, &t.OrganizationID, &t.Name, &t.Alias, &t.Integration, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query ticket tracker: %w", err)
	}
	return &t, nil
}
