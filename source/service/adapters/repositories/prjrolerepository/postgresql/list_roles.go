package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) ListRoles(ctx context.Context) ([]project.Role, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, name, description FROM prj_roles ORDER BY name ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("query project roles: %w", err)
	}
	defer rows.Close()

	var out []project.Role
	for rows.Next() {
		var role project.Role
		if err := rows.Scan(&role.ID, &role.Name, &role.Description); err != nil {
			return nil, fmt.Errorf("scan project role: %w", err)
		}
		out = append(out, role)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate project roles: %w", err)
	}
	return out, nil
}
