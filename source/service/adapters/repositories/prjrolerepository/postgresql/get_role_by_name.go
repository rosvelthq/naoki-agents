package postgresql

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) GetRoleByName(ctx context.Context, name string) (*project.Role, error) {
	var role project.Role
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, name, description FROM prj_roles WHERE name = $1`,
		name,
	).Scan(&role.ID, &role.Name, &role.Description)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query project role by name: %w", err)
	}
	return &role, nil
}
