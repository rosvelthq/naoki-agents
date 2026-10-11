package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.NaokifileHeadRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

func (r *Repository) Get(ctx context.Context, organizationID, projectID, repositoryID string) (*naokifile.Head, error) {
	if organizationID == "" || projectID == "" || repositoryID == "" {
		return nil, errors.New("organization_id, project_id and repository_id are required")
	}
	out, err := r.scanRow(r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT organization_id, project_id, repository_id, head_revision_id, source_kind, version, superseded_at, updated_at
		 FROM wsp_naokifiles
		 WHERE organization_id = $1 AND project_id = $2 AND repository_id = $3`,
		organizationID, projectID, repositoryID,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get naokifile head: %w", err)
	}
	return out, nil
}

func (r *Repository) Set(ctx context.Context, head naokifile.Head, expectedVersion int64) (*naokifile.Head, error) {
	if head.OrganizationID == "" || head.ProjectID == "" || head.RepositoryID == "" || head.HeadRevisionID == "" || !head.SourceKind.IsValid() {
		return nil, errors.New("organization_id, project_id, repository_id, head_revision_id and valid source_kind are required")
	}
	out, err := r.scanRow(r.pg.Conn(ctx).QueryRowContext(ctx,
		`WITH updated AS (
		    UPDATE wsp_naokifiles
		    SET head_revision_id = $4,
		        source_kind = $5,
		        version = version + 1,
		        superseded_at = NULL,
		        updated_at = now()
		    WHERE organization_id = $1 AND project_id = $2 AND repository_id = $3 AND version = $6
		    RETURNING organization_id, project_id, repository_id, head_revision_id, source_kind, version, superseded_at, updated_at
		 ), inserted AS (
		    INSERT INTO wsp_naokifiles (
		        organization_id, project_id, repository_id, head_revision_id, source_kind, version, superseded_at, updated_at
		    ) SELECT $1, $2, $3, $4, $5, 1, NULL, now()
		      WHERE $6 = 0
		        AND NOT EXISTS (
		            SELECT 1 FROM wsp_naokifiles
		            WHERE organization_id = $1 AND project_id = $2 AND repository_id = $3
		        )
		    RETURNING organization_id, project_id, repository_id, head_revision_id, source_kind, version, superseded_at, updated_at
		 )
		 SELECT * FROM updated
		 UNION ALL
		 SELECT * FROM inserted`,
		head.OrganizationID, head.ProjectID, head.RepositoryID, head.HeadRevisionID, head.SourceKind, expectedVersion,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, naokifile.ErrRevisionConflict
	}
	if err != nil {
		return nil, fmt.Errorf("set naokifile head: %w", err)
	}
	return out, nil
}

func (r *Repository) Clear(ctx context.Context, organizationID, projectID, repositoryID string, expectedVersion int64) (*naokifile.Head, error) {
	if organizationID == "" || projectID == "" || repositoryID == "" {
		return nil, errors.New("organization_id, project_id and repository_id are required")
	}
	out, err := r.scanRow(r.pg.Conn(ctx).QueryRowContext(ctx,
		`UPDATE wsp_naokifiles
		 SET head_revision_id = NULL,
		     source_kind = NULL,
		     version = version + 1,
		     superseded_at = now(),
		     updated_at = now()
		 WHERE organization_id = $1 AND project_id = $2 AND repository_id = $3 AND version = $4
		 RETURNING organization_id, project_id, repository_id, head_revision_id, source_kind, version, superseded_at, updated_at`,
		organizationID, projectID, repositoryID, expectedVersion,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, naokifile.ErrRevisionConflict
	}
	if err != nil {
		return nil, fmt.Errorf("clear naokifile head: %w", err)
	}
	return out, nil
}

func (r *Repository) scanRow(row *sql.Row) (*naokifile.Head, error) {
	var (
		out                        naokifile.Head
		headRevisionID, sourceKind sql.NullString
		supersededAt               sql.NullTime
	)
	if err := row.Scan(
		&out.OrganizationID, &out.ProjectID, &out.RepositoryID, &headRevisionID, &sourceKind,
		&out.Version, &supersededAt, &out.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if headRevisionID.Valid {
		out.HeadRevisionID = headRevisionID.String
	}
	if sourceKind.Valid {
		out.SourceKind = naokifile.SourceKind(sourceKind.String)
	}
	if supersededAt.Valid {
		t := supersededAt.Time
		out.SupersededAt = &t
	}
	return &out, nil
}
