package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/auth"
)

func (r *Repository) Create(ctx context.Context, account auth.Account) error {
	rid := account.RID
	if rid == "" {
		rid = account.ID
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO idn_accounts (id, rid, name, created_at, updated_at)
		 VALUES ($1, $2, $3, now(), now())`,
		account.ID, rid, account.Name,
	)
	if err != nil {
		return fmt.Errorf("insert account: %w", err)
	}
	return nil
}
