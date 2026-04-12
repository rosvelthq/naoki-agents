package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) IsMember(ctx context.Context, accountID, organizationID string) (bool, error) {
	var exists bool
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT EXISTS(
			SELECT 1 FROM account_organizations
			WHERE account_id = $1 AND organization_id = $2
		)`,
		accountID, organizationID,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("query account_organization membership: %w", err)
	}
	return exists, nil
}
