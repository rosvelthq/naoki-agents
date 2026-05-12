package postgresql

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/service/core/domain/organization"
)

func (r *Repository) GetRoleByName(ctx context.Context, name string) (*organization.Role, error) {
	var role organization.Role
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, name, description FROM org_roles WHERE name = $1`,
		name,
	).Scan(&role.ID, &role.Name, &role.Description)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query org role by name: %w", err)
	}
	return &role, nil
}
