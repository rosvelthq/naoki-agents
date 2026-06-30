// Package postgresql is the [output.ProjectEnvRepository] adapter
// backed by the project_envs table.
package postgresql

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/projectenv"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.ProjectEnvRepository = (*Repository)(nil)

type Repository struct {
	pg  *postgresql.Client
	org input.CurrentOrganization
}

func NewRepository(pg *postgresql.Client, org input.CurrentOrganization) *Repository {
	return &Repository{pg: pg, org: org}
}

func (r *Repository) ListByProject(ctx context.Context, projectID string) ([]projectenv.Env, error) {
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, organization_id, project_id, name, value, created_at, updated_at
		 FROM wsp_envs
		 WHERE organization_id = $1 AND project_id = $2
		 ORDER BY name`,
		r.org.ID(), projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("query project_envs: %w", err)
	}
	defer rows.Close()

	var out []projectenv.Env
	for rows.Next() {
		var e projectenv.Env
		if err := rows.Scan(&e.ID, &e.OrganizationID, &e.ProjectID, &e.Name, &e.Value, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan project_envs: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *Repository) Upsert(ctx context.Context, e projectenv.Env) error {
	if e.ProjectID == "" || e.Name == "" {
		return errors.New("project_id and name are required")
	}

	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO wsp_envs (organization_id, project_id, name, value, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, now(), now())
		 ON CONFLICT (organization_id, project_id, name) DO UPDATE SET
		    value      = EXCLUDED.value,
		    updated_at = now()`,
		r.org.ID(), e.ProjectID, e.Name, e.Value,
	)
	if err != nil {
		return fmt.Errorf("upsert project_envs: %w", err)
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, projectID, name string) error {
	if projectID == "" || name == "" {
		return errors.New("project_id and name are required")
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM wsp_envs
		 WHERE organization_id = $1 AND project_id = $2 AND name = $3`,
		r.org.ID(), projectID, name,
	)
	if err != nil {
		return fmt.Errorf("delete project_envs: %w", err)
	}
	return nil
}
