package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) MarkUsed(ctx context.Context, token string, acceptedBy string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE invite_tokens SET used = true, accepted_by = $1 WHERE token = $2`,
		acceptedBy, token,
	)
	if err != nil {
		return fmt.Errorf("mark invite token used: %w", err)
	}
	return nil
}
