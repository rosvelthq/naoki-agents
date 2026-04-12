package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/tickettracker"
)

func (r *Repository) ListByOrganization(ctx context.Context, organizationID string, offset, limit int) ([]tickettracker.TicketTracker, int, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, organization_id, name, alias, integration, created_at, updated_at,
		        count(*) OVER() AS total
		 FROM ticket_trackers
		 WHERE organization_id = $1
		 ORDER BY name
		 OFFSET $2 LIMIT NULLIF($3, 0)`,
		organizationID, offset, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query ticket trackers: %w", err)
	}
	defer rows.Close()

	var items []tickettracker.TicketTracker
	var total int
	for rows.Next() {
		var t tickettracker.TicketTracker
		if err := rows.Scan(&t.ID, &t.OrganizationID, &t.Name, &t.Alias, &t.Integration, &t.CreatedAt, &t.UpdatedAt, &total); err != nil {
			return nil, 0, fmt.Errorf("scan ticket tracker: %w", err)
		}
		items = append(items, t)
	}
	return items, total, rows.Err()
}
