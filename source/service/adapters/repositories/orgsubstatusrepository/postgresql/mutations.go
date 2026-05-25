package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) Create(ctx context.Context, organizationID string, status ticket.Status, label string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO org_sub_statuses (organization_id, status, label)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (organization_id, status, label) DO NOTHING`,
		organizationID, string(status), label,
	)
	if err != nil {
		return fmt.Errorf("insert org sub status: %w", err)
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, organizationID string, status ticket.Status, label string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM org_sub_statuses
		 WHERE organization_id = $1 AND status = $2 AND label = $3`,
		organizationID, string(status), label,
	)
	if err != nil {
		return fmt.Errorf("delete org sub status: %w", err)
	}
	return nil
}
