package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/tickettracker"
)

func (r *Repository) ListByProject(ctx context.Context, projectID string, offset, limit int) ([]tickettracker.TicketTracker, int, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT t.id, t.project_id, t.organization_id, t.name, t.alias, t.integration, t.created_at, t.updated_at,
		        count(*) OVER() AS total
		 FROM tkt_trackers t
		 WHERE t.organization_id = $1 AND t.project_id = $2
		 ORDER BY t.name
		 OFFSET $3 LIMIT NULLIF($4, 0)`,
		r.org.ID(), projectID, offset, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query ticket trackers: %w", err)
	}
	defer rows.Close()

	var items []tickettracker.TicketTracker
	var total int
	for rows.Next() {
		var t tickettracker.TicketTracker
		if err := rows.Scan(&t.ID, &t.ProjectID, &t.OrganizationID, &t.Name, &t.Alias, &t.Integration, &t.CreatedAt, &t.UpdatedAt, &total); err != nil {
			return nil, 0, fmt.Errorf("scan ticket tracker: %w", err)
		}
		items = append(items, t)
	}
	return items, total, rows.Err()
}
