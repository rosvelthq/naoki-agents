package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) Remove(ctx context.Context, projectID, accountID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM prj_members WHERE project_id = $1 AND account_id = $2`,
		projectID, accountID,
	)
	if err != nil {
		return fmt.Errorf("remove project member: %w", err)
	}
	return nil
}
