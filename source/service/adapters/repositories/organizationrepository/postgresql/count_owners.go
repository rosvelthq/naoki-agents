package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) CountOwners(ctx context.Context, organizationID string) (int, error) {
	var count int
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT COUNT(*) FROM org_members
		 WHERE organization_id = $1 AND is_organization_owner = true`,
		organizationID,
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count owners: %w", err)
	}
	return count, nil
}
