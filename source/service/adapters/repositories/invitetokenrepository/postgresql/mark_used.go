package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/invite"
)

func (r *Repository) MarkUsed(ctx context.Context, token string, acceptedBy string) (bool, error) {
	tokenHash := invite.HashToken(token)
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE invite_tokens SET used = true, accepted_by = $1
		 WHERE organization_id = $2 AND token_hash = $3 AND used = false`,
		acceptedBy, r.org.ID(), tokenHash,
	)
	if err != nil {
		return false, fmt.Errorf("mark invite token used: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}
