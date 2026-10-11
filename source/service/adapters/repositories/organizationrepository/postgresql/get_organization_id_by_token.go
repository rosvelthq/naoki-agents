package postgresql

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/service/core/domain/invite"
)

func (r *Repository) GetOrganizationIDByToken(ctx context.Context, token string) (string, error) {
	tokenHash := invite.HashToken(token)
	var orgID string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT organization_id FROM invite_tokens WHERE token_hash = $1`,
		tokenHash,
	).Scan(&orgID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("query invite token organization: %w", err)
	}
	return orgID, nil
}
