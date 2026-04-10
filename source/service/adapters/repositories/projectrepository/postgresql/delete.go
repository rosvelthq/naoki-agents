package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) Delete(ctx context.Context, organizationID, name string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM projects WHERE organization_id = $1 AND name = $2`,
		organizationID, name,
	)
	if err != nil {
		return fmt.Errorf("delete project: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("project not found: %s", name)
	}
	return nil
}
