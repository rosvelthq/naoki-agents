package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) Delete(ctx context.Context, projectID string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM prj_projects WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), projectID,
	)
	if err != nil {
		return fmt.Errorf("delete project: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("project not found: %s", projectID)
	}
	return nil
}
