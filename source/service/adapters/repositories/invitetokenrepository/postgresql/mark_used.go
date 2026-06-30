package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) MarkUsed(ctx context.Context, token string, acceptedBy string) (bool, error) {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE invite_tokens SET used = true, accepted_by = $1
		 WHERE organization_id = $2 AND token = $3 AND used = false`,
		acceptedBy, r.org.ID(), token,
	)
	if err != nil {
		return false, fmt.Errorf("mark invite token used: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}
