package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) GetByID(ctx context.Context, organizationID, projectID string) (*project.Project, error) {
	var p project.Project
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, name, description, organization_id
		 FROM prj_projects
		 WHERE organization_id = $1 AND id = $2`,
		organizationID, projectID,
	).Scan(&p.ID, &p.Name, &p.Description, &p.OrganizationID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query project: %w", err)
	}
	return &p, nil
}
