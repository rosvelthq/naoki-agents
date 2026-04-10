package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) ListIssTrackers(ctx context.Context, projectID string) ([]project.IssTracker, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, project_id, adapter, dashboard_id, enabled
		 FROM isstrackers
		 WHERE project_id = $1
		 ORDER BY created_at`,
		projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("query isstrackers: %w", err)
	}
	defer rows.Close()

	var items []project.IssTracker
	for rows.Next() {
		var t project.IssTracker
		if err := rows.Scan(&t.ID, &t.ProjectID, &t.Adapter, &t.DashboardID, &t.Enabled); err != nil {
			return nil, fmt.Errorf("scan isstracker: %w", err)
		}
		items = append(items, t)
	}
	return items, rows.Err()
}
