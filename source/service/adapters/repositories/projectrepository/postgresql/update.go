package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) Update(ctx context.Context, organizationID, projectID, name string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE prj_projects SET name = $3, updated_at = now()
		 WHERE organization_id = $1 AND id = $2`,
		organizationID, projectID, name,
	)
	if err != nil {
		return fmt.Errorf("update project: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("project not found: %s", projectID)
	}
	return nil
}
