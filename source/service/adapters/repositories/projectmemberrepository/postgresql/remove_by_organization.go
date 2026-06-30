package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) RemoveByOrganization(ctx context.Context, accountID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM prj_members
		 WHERE organization_id = $1 AND account_id = $2`,
		r.org.ID(), accountID,
	)
	if err != nil {
		return fmt.Errorf("remove project members by organization: %w", err)
	}
	return nil
}
