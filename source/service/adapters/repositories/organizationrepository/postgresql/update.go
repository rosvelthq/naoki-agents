package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/organization"
)

func (r *Repository) Update(ctx context.Context, org organization.Organization) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE org_organizations
		 SET name = $1, updated_at = now()
		 WHERE id = $2 AND deleted_at IS NULL`,
		org.Name, org.ID,
	)
	if err != nil {
		return fmt.Errorf("update organization: %w", err)
	}
	return nil
}
