package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) GetPermissions(ctx context.Context, roleID string) ([]project.Permission, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT p.id, p.resource, p.action, p.description
		 FROM prj_permissions p
		 INNER JOIN prj_role_permissions rp ON rp.permission_id = p.id
		 WHERE rp.role_id = $1
		 ORDER BY p.resource, p.action`,
		roleID,
	)
	if err != nil {
		return nil, fmt.Errorf("query project permissions: %w", err)
	}
	defer rows.Close()

	var out []project.Permission
	for rows.Next() {
		var p project.Permission
		if err := rows.Scan(&p.ID, &p.Resource, &p.Action, &p.Description); err != nil {
			return nil, fmt.Errorf("scan project permission: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate project permissions: %w", err)
	}
	return out, nil
}
