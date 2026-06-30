package postgresql

import (
	"context"
	"database/sql"
	"fmt"
)

func (r *Repository) GetOrganizationIDByToken(ctx context.Context, token string) (string, error) {
	var orgID string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT organization_id FROM invite_tokens WHERE token = $1`,
		token,
	).Scan(&orgID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("query invite token organization: %w", err)
	}
	return orgID, nil
}
