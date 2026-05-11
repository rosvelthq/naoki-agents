package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) Exists(ctx context.Context, id string) (bool, error) {
	var exists bool
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM idn_accounts WHERE id = $1)`,
		id,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check account exists: %w", err)
	}
	return exists, nil
}
