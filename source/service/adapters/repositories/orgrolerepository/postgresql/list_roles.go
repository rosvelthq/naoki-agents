package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/organization"
)

func (r *Repository) ListRoles(ctx context.Context) ([]organization.Role, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, name, description FROM org_roles ORDER BY name ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("query org roles: %w", err)
	}
	defer rows.Close()

	var out []organization.Role
	for rows.Next() {
		var role organization.Role
		if err := rows.Scan(&role.ID, &role.Name, &role.Description); err != nil {
			return nil, fmt.Errorf("scan org role: %w", err)
		}
		out = append(out, role)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate org roles: %w", err)
	}
	return out, nil
}
