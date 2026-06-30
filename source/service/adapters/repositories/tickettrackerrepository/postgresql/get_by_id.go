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
		`SELECT t.id, t.project_id, t.organization_id, t.name, t.alias, t.integration, t.created_at, t.updated_at
		 FROM tkt_trackers t
		 WHERE t.organization_id = $1 AND t.id = $2`,
		r.org.ID(), id,
	).Scan(&t.ID, &t.ProjectID, &t.OrganizationID, &t.Name, &t.Alias, &t.Integration, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query ticket tracker: %w", err)
	}
	return &t, nil
}
