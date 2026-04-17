package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) Remove(ctx context.Context, id string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM vcs_installations WHERE id = $1`, id,
	)
	if err != nil {
		return fmt.Errorf("delete vcs installation: %w", err)
	}
	return nil
}
