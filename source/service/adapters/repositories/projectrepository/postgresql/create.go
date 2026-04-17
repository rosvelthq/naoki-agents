package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) Create(ctx context.Context, p project.Project) (string, error) {
	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO projects (name, organization_id, created_at, updated_at)
		 VALUES ($1, $2, now(), now())
		 RETURNING id`,
		p.Name, p.OrganizationID,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert project: %w", err)
	}
	return id, nil
}
