package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) CountByOrganization(ctx context.Context, organizationID string) (int64, error) {
	if organizationID == "" {
		return 0, fmt.Errorf("organization_id is required")
	}
	var n int64
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT COUNT(*) FROM tkt_tickets
		 WHERE organization_id = $1 AND status <> 'CANCELLED'`,
		organizationID,
	).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count tkt_tickets: %w", err)
	}
	return n, nil
}
