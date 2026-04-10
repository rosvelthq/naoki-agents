package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/auth"
)

func (r *Repository) Create(ctx context.Context, account auth.Account) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO accounts (id, name, created_at, updated_at)
		 VALUES ($1, $2, now(), now())`,
		account.ID, account.Name,
	)
	if err != nil {
		return fmt.Errorf("insert account: %w", err)
	}
	return nil
}
