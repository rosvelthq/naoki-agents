package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) Delete(ctx context.Context, organizationID, id string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM org_agents WHERE id = $1 AND organization_id = $2`,
		id, organizationID,
	)
	if err != nil {
		return fmt.Errorf("delete org agent: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("org agent not found: %s", id)
	}
	return nil
}
