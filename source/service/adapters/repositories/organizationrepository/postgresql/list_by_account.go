package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/organization"
)

func (r *Repository) ListByAccount(ctx context.Context, accountID string) ([]organization.Organization, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT o.id, o.name, o.administrator_account_id
		 FROM organizations o
		 INNER JOIN account_organizations ao ON ao.organization_id = o.id
		 WHERE ao.account_id = $1
		 ORDER BY o.name ASC`,
		accountID,
	)
	if err != nil {
		return nil, fmt.Errorf("query organizations for account: %w", err)
	}
	defer rows.Close()

	var out []organization.Organization
	for rows.Next() {
		var o organization.Organization
		if err := rows.Scan(&o.ID, &o.Name, &o.AdministratorAccount); err != nil {
			return nil, fmt.Errorf("scan organization: %w", err)
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate organizations: %w", err)
	}
	return out, nil
}
