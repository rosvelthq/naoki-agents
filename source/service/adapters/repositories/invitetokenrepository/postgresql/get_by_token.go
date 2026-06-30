package postgresql

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/service/core/domain/invite"
)

func (r *Repository) GetByToken(ctx context.Context, token string) (*invite.InviteToken, error) {
	var t invite.InviteToken
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, token, organization_id, email, role_id, accepted_by, expires_at, used
		 FROM invite_tokens
		 WHERE organization_id = $1 AND token = $2`,
		r.org.ID(), token,
	).Scan(&t.ID, &t.Token, &t.OrganizationID, &t.Email, &t.RoleID,
		&t.AcceptedBy, &t.ExpiresAt, &t.Used)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query invite token: %w", err)
	}
	return &t, nil
}
