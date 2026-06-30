package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) Remove(ctx context.Context, projectID, accountID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM prj_members
		 WHERE organization_id = $1 AND project_id = $2 AND account_id = $3`,
		r.org.ID(), projectID, accountID,
	)
	if err != nil {
		return fmt.Errorf("remove project member: %w", err)
	}
	return nil
}
