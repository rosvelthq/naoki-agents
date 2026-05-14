package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) RemoveMember(ctx context.Context, organizationID, accountID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM org_members
		 WHERE organization_id = $1 AND account_id = $2`,
		organizationID, accountID,
	)
	if err != nil {
		return fmt.Errorf("remove member: %w", err)
	}
	return nil
}
