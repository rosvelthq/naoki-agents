package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) Delete(ctx context.Context, id string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE org_organizations SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL`,
		id,
	)
	if err != nil {
		return fmt.Errorf("delete organization: %w", err)
	}
	return nil
}
