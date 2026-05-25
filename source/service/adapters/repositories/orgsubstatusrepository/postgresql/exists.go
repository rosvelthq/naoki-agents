package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) Exists(ctx context.Context, organizationID string, status ticket.Status, label string) (bool, error) {
	if label == string(status) {
		// Builtin: always allowed.
		return true, nil
	}
	var exists bool
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT EXISTS(
			SELECT 1 FROM org_sub_statuses
			WHERE organization_id = $1 AND status = $2 AND label = $3
		)`,
		organizationID, string(status), label,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check org sub status: %w", err)
	}
	return exists, nil
}
