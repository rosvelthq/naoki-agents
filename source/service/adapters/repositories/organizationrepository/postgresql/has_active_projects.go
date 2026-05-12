package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) HasActiveProjects(ctx context.Context, id string) (bool, error) {
	var exists bool
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT EXISTS(
			SELECT 1 FROM prj_projects
			WHERE organization_id = $1
		)`,
		id,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check active projects: %w", err)
	}
	return exists, nil
}
