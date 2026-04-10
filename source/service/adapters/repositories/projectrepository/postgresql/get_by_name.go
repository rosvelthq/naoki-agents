package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) GetByName(ctx context.Context, organizationID, name string) (*project.Project, error) {
	var p project.Project
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, name, base_branch, organization_id
		 FROM projects
		 WHERE organization_id = $1 AND name = $2`,
		organizationID, name,
	).Scan(&p.ID, &p.Name, &p.BaseBranch, &p.OrganizationID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query project: %w", err)
	}
	return &p, nil
}
