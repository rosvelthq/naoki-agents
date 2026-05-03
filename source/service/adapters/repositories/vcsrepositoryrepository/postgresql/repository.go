package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.VCSRepositoryRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

// hydratedSelect joins the earliest link to surface a representative
// default_branch on the Repository row. Empty when no link exists yet.
const hydratedSelect = `
	SELECT
	    r.id, r.installation_id, i.installation_rid, r.repository_rid, r.full_name,
	    COALESCE((
	        SELECT l.default_branch
	        FROM vcs_repository_links l
	        WHERE l.repository_id = r.id
	        ORDER BY l.created_at
	        LIMIT 1
	    ), '') AS default_branch,
	    r.created_at, r.updated_at
	FROM vcs_repositories r
	JOIN vcs_installations i ON i.id = r.installation_id
`

func (r *Repository) GetByID(ctx context.Context, id string) (*vcs.Repository, error) {
	var out vcs.Repository
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		hydratedSelect+` WHERE r.id = $1`,
		id,
	).Scan(&out.ID, &out.InstallationID, &out.InstallationRID, &out.RepositoryRID, &out.FullName, &out.DefaultBranch, &out.CreatedAt, &out.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get vcs repository: %w", err)
	}
	return &out, nil
}

func (r *Repository) GetByInstallationAndRID(ctx context.Context, installationID string, repositoryRID int64) (*vcs.Repository, error) {
	var out vcs.Repository
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		hydratedSelect+` WHERE r.installation_id = $1 AND r.repository_rid = $2`,
		installationID, repositoryRID,
	).Scan(&out.ID, &out.InstallationID, &out.InstallationRID, &out.RepositoryRID, &out.FullName, &out.DefaultBranch, &out.CreatedAt, &out.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get vcs repository by installation+rid: %w", err)
	}
	return &out, nil
}

// Upsert refreshes the snapshot fields of an existing row matched by
// (installation_id, repository_rid), or inserts a new row. default_branch
// is intentionally not written here — it lives on vcs_repository_links.
func (r *Repository) Upsert(ctx context.Context, repo vcs.Repository) (*vcs.Repository, error) {
	if repo.InstallationID == "" || repo.RepositoryRID == 0 || repo.FullName == "" {
		return nil, errors.New("installation_id, repository_rid and full_name are required")
	}
	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO vcs_repositories
		    (installation_id, repository_rid, full_name, created_at, updated_at)
		 VALUES ($1, $2, $3, now(), now())
		 ON CONFLICT (installation_id, repository_rid) DO UPDATE SET
		    full_name  = EXCLUDED.full_name,
		    updated_at = now()
		 RETURNING id`,
		repo.InstallationID, repo.RepositoryRID, repo.FullName,
	).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("upsert vcs repository: %w", err)
	}
	return r.GetByID(ctx, id)
}

func (r *Repository) ListByInstallation(ctx context.Context, installationID string) ([]vcs.Repository, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		hydratedSelect+` WHERE r.installation_id = $1 ORDER BY r.full_name`,
		installationID,
	)
	if err != nil {
		return nil, fmt.Errorf("list vcs repositories: %w", err)
	}
	defer rows.Close()

	var out []vcs.Repository
	for rows.Next() {
		var repo vcs.Repository
		if err := rows.Scan(
			&repo.ID, &repo.InstallationID, &repo.InstallationRID, &repo.RepositoryRID,
			&repo.FullName, &repo.DefaultBranch,
			&repo.CreatedAt, &repo.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan vcs repository: %w", err)
		}
		out = append(out, repo)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate vcs repositories: %w", err)
	}
	return out, nil
}
