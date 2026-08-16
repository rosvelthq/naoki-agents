package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) CountActiveMembers(ctx context.Context, organizationID string) (int64, error) {
	if organizationID == "" {
		return 0, fmt.Errorf("organization_id is required")
	}
	var n int64
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT COUNT(*) FROM org_members
		 WHERE organization_id = $1 AND status = 'ACTIVE'`,
		organizationID,
	).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count active members: %w", err)
	}
	return n, nil
}
