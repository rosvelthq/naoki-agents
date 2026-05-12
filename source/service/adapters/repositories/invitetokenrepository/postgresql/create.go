package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/invite"
)

func (r *Repository) Create(ctx context.Context, token invite.InviteToken) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO invite_tokens (token, organization_id, email, role_id, expires_at, used, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, now())`,
		token.Token, token.OrganizationID, token.Email, token.RoleID,
		token.ExpiresAt, token.Used,
	)
	if err != nil {
		return fmt.Errorf("insert invite token: %w", err)
	}
	return nil
}
