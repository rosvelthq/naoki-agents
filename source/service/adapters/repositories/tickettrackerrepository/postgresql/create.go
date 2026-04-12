package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/tickettracker"
)

func (r *Repository) Create(ctx context.Context, t tickettracker.TicketTracker) (string, error) {
	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO ticket_trackers (organization_id, name, alias, integration, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, now(), now())
		 RETURNING id`,
		t.OrganizationID, t.Name, t.Alias, string(t.Integration),
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert ticket tracker: %w", err)
	}
	return id, nil
}
