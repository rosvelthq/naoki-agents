package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) AddMember(ctx context.Context, accountID, organizationID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO account_organizations (account_id, organization_id, created_at)
		 VALUES ($1, $2, now())`,
		accountID, organizationID,
	)
	if err != nil {
		return fmt.Errorf("insert account_organization: %w", err)
	}
	return nil
}
