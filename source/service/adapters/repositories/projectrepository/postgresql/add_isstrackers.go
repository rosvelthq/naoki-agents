package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) AddIssTrackers(ctx context.Context, trackers []project.IssTracker) error {
	for _, t := range trackers {
		_, err := r.pg.Conn(ctx).ExecContext(ctx,
			`INSERT INTO isstrackers (project_id, adapter, dashboard_id, enabled, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, now(), now())`,
			t.ProjectID, t.Adapter, t.DashboardID, t.Enabled,
		)
		if err != nil {
			return fmt.Errorf("insert isstracker: %w", err)
		}
	}
	return nil
}
