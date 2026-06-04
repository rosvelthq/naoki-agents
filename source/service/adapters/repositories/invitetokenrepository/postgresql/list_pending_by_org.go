package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/invite"
)

func (r *Repository) ListPendingByOrganization(ctx context.Context, organizationID string) ([]invite.InviteToken, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, token, organization_id, email, role_id, accepted_by, expires_at, created_at, used
		 FROM invite_tokens
		 WHERE organization_id = $1
		   AND used = false
		   AND expires_at > now()
		 ORDER BY created_at DESC`,
		organizationID,
	)
	if err != nil {
		return nil, fmt.Errorf("query pending invite tokens: %w", err)
	}
	defer rows.Close()

	out := make([]invite.InviteToken, 0)
	for rows.Next() {
		var t invite.InviteToken
		if err := rows.Scan(
			&t.ID, &t.Token, &t.OrganizationID, &t.Email, &t.RoleID,
			&t.AcceptedBy, &t.ExpiresAt, &t.CreatedAt, &t.Used,
		); err != nil {
			return nil, fmt.Errorf("scan invite token: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate invite tokens: %w", err)
	}
	return out, nil
}
