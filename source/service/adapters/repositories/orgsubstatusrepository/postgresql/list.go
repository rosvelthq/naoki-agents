package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) List(ctx context.Context, organizationID string, status ticket.Status) ([]string, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT label FROM org_sub_statuses
		 WHERE organization_id = $1 AND status = $2
		 ORDER BY label`,
		organizationID, string(status),
	)
	if err != nil {
		return nil, fmt.Errorf("list org sub statuses: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var label string
		if err := rows.Scan(&label); err != nil {
			return nil, fmt.Errorf("scan label: %w", err)
		}
		out = append(out, label)
	}
	return out, rows.Err()
}
