package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) RemoveIssTrackers(ctx context.Context, projectID string, adapter, dashboardID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM isstrackers
		 WHERE project_id = $1 AND adapter = $2 AND dashboard_id = $3`,
		projectID, adapter, dashboardID,
	)
	if err != nil {
		return fmt.Errorf("delete isstracker: %w", err)
	}
	return nil
}
