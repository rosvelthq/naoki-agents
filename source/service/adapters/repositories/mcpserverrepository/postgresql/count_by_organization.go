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
		`SELECT COUNT(*) FROM wsp_mcp_servers WHERE organization_id = $1`,
		organizationID,
	).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count wsp_mcp_servers: %w", err)
	}
	return n, nil
}
