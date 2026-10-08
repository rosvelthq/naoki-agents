package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.VCSLinkSetupRepository = (*SetupRepository)(nil)

// SetupRepository persists vcs_link_setups next to the links they become.
type SetupRepository struct {
	pg  *postgresql.Client
	org input.CurrentOrganization
}

func NewSetupRepository(pg *postgresql.Client, org input.CurrentOrganization) *SetupRepository {
	return &SetupRepository{pg: pg, org: org}
}

const setupColumns = `id, organization_id, project_id, template_id, repository_name, stage,
	COALESCE(error, ''), COALESCE(job_id::text, ''), COALESCE(link_id::text, ''),
	COALESCE(created_by_user_id::text, ''), created_at, updated_at`

func (r *SetupRepository) Create(ctx context.Context, s vcs.LinkSetup) (string, error) {
	if s.ProjectID == "" || s.TemplateID == "" || s.RepositoryName == "" {
		return "", errors.New("project_id, template_id and repository_name are required")
	}
	stage := s.Stage
	if stage == "" {
		stage = vcs.LinkSetupQueued
	}
	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO vcs_link_setups
		    (organization_id, project_id, template_id, repository_name, stage, created_by_user_id, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, NULLIF($6, '')::uuid, now(), now())
		 RETURNING id`,
		r.org.ID(), s.ProjectID, s.TemplateID, s.RepositoryName, string(stage), s.CreatedByUserID,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("create link setup: %w", err)
	}
	return id, nil
}

func (r *SetupRepository) SetJob(ctx context.Context, id, jobID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE vcs_link_setups SET job_id = NULLIF($3, '')::uuid, updated_at = now()
		 WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), id, jobID,
	)
	if err != nil {
		return fmt.Errorf("set link setup job: %w", err)
	}
	return nil
}

func (r *SetupRepository) Advance(ctx context.Context, id string, stage vcs.LinkSetupStage, errText, linkID string) error {
	if stage != vcs.LinkSetupFailed {
		errText = ""
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE vcs_link_setups
		 SET stage = $3, error = NULLIF($4, ''),
		     link_id = COALESCE(NULLIF($5, '')::uuid, link_id), updated_at = now()
		 WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), id, string(stage), errText, linkID,
	)
	if err != nil {
		return fmt.Errorf("advance link setup: %w", err)
	}
	return nil
}

func (r *SetupRepository) Remove(ctx context.Context, id string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM vcs_link_setups WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), id,
	)
	if err != nil {
		return fmt.Errorf("remove link setup: %w", err)
	}
	return nil
}

func (r *SetupRepository) GetByID(ctx context.Context, id string) (*vcs.LinkSetup, error) {
	row := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT `+setupColumns+` FROM vcs_link_setups WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), id,
	)
	s, err := scanSetup(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get link setup: %w", err)
	}
	return &s, nil
}

func (r *SetupRepository) ListByProject(ctx context.Context, projectID string, limit int) ([]vcs.LinkSetup, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT `+setupColumns+` FROM vcs_link_setups
		 WHERE organization_id = $1 AND project_id = $2
		 ORDER BY created_at DESC
		 LIMIT $3`,
		r.org.ID(), projectID, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("list link setups: %w", err)
	}
	defer rows.Close()

	var out []vcs.LinkSetup
	for rows.Next() {
		s, err := scanSetup(rows)
		if err != nil {
			return nil, fmt.Errorf("scan link setup: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate link setups: %w", err)
	}
	return out, nil
}

type setupScanner interface {
	Scan(dest ...any) error
}

func scanSetup(row setupScanner) (vcs.LinkSetup, error) {
	var s vcs.LinkSetup
	var stage string
	err := row.Scan(
		&s.ID, &s.OrganizationID, &s.ProjectID, &s.TemplateID, &s.RepositoryName, &stage,
		&s.Error, &s.JobID, &s.LinkID, &s.CreatedByUserID, &s.CreatedAt, &s.UpdatedAt,
	)
	s.Stage = vcs.LinkSetupStage(stage)
	return s, err
}
