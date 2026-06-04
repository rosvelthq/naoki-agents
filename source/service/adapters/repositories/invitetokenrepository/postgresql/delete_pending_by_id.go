package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) DeletePendingByID(ctx context.Context, organizationID, inviteID string) (bool, error) {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM invite_tokens
		 WHERE id = $1
		   AND organization_id = $2
		   AND used = false
		   AND expires_at > now()`,
		inviteID, organizationID,
	)
	if err != nil {
		return false, fmt.Errorf("delete pending invite token: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}
