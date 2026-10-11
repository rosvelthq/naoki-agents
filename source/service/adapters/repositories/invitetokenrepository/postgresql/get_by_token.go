package postgresql

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/service/core/domain/invite"
)

func (r *Repository) GetByToken(ctx context.Context, token string) (*invite.InviteToken, error) {
	tokenHash := invite.HashToken(token)
	var t invite.InviteToken
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, organization_id, email, role_id, accepted_by, expires_at, used
		 FROM invite_tokens
		 WHERE organization_id = $1 AND token_hash = $2`,
		r.org.ID(), tokenHash,
	).Scan(&t.ID, &t.OrganizationID, &t.Email, &t.RoleID,
		&t.AcceptedBy, &t.ExpiresAt, &t.Used)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query invite token: %w", err)
	}
	t.Token = token
	return &t, nil
}
