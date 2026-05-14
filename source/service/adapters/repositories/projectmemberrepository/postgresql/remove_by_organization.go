package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) RemoveByOrganization(ctx context.Context, organizationID, accountID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM prj_members
		 WHERE account_id = $1
		 AND project_id IN (SELECT id FROM prj_projects WHERE organization_id = $2)`,
		accountID, organizationID,
	)
	if err != nil {
		return fmt.Errorf("remove project members by organization: %w", err)
	}
	return nil
}
