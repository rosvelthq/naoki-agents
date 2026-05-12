package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/organization"
)

func (r *Repository) GetPermissions(ctx context.Context, roleID string) ([]organization.Permission, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT p.id, p.resource, p.action, p.description
		 FROM org_permissions p
		 INNER JOIN org_role_permissions rp ON rp.permission_id = p.id
		 WHERE rp.role_id = $1
		 ORDER BY p.resource, p.action`,
		roleID,
	)
	if err != nil {
		return nil, fmt.Errorf("query org permissions: %w", err)
	}
	defer rows.Close()

	var out []organization.Permission
	for rows.Next() {
		var p organization.Permission
		if err := rows.Scan(&p.ID, &p.Resource, &p.Action, &p.Description); err != nil {
			return nil, fmt.Errorf("scan org permission: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate org permissions: %w", err)
	}
	return out, nil
}
