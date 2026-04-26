package postgresql

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.VCSRepositoryLinkRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

func (r *Repository) Create(ctx context.Context, link vcs.RepositoryLink) (string, error) {
	if link.ProjectID == "" || link.InstallationID == "" || link.RepositoryRID == 0 ||
		link.FullName == "" || link.CreatedByUserID == "" {
		return "", errors.New("project_id, installation_id, repository_rid, full_name and created_by_user_id are required")
	}
	defaultBranch := link.DefaultBranch
	if defaultBranch == "" {
		defaultBranch = "main"
	}
	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO vcs_repository_links
		    (project_id, installation_id, repository_rid, full_name, default_branch,
		     created_by_user_id, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, now(), now())
		 RETURNING id`,
		link.ProjectID, link.InstallationID, link.RepositoryRID, link.FullName,
		defaultBranch, link.CreatedByUserID,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("create repository link: %w", err)
	}
	return id, nil
}

func (r *Repository) ListByProject(ctx context.Context, projectID string) ([]vcs.RepositoryLink, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, project_id, installation_id, repository_rid, full_name, default_branch,
		        created_by_user_id, created_at, updated_at
		 FROM vcs_repository_links
		 WHERE project_id = $1
		 ORDER BY created_at`,
		projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("list repository links: %w", err)
	}
	defer rows.Close()

	var out []vcs.RepositoryLink
	for rows.Next() {
		var link vcs.RepositoryLink
		if err := rows.Scan(
			&link.ID, &link.ProjectID, &link.InstallationID, &link.RepositoryRID,
			&link.FullName, &link.DefaultBranch,
			&link.CreatedByUserID, &link.CreatedAt, &link.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan repository link: %w", err)
		}
		out = append(out, link)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate repository links: %w", err)
	}
	return out, nil
}

func (r *Repository) Remove(ctx context.Context, id string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM vcs_repository_links WHERE id = $1`, id,
	)
	if err != nil {
		return fmt.Errorf("delete repository link: %w", err)
	}
	return nil
}

func (r *Repository) ExistsByRepository(ctx context.Context, projectID, installationID string, repositoryRID int64) (bool, error) {
	var exists bool
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT EXISTS(
		    SELECT 1 FROM vcs_repository_links
		    WHERE project_id = $1 AND installation_id = $2 AND repository_rid = $3
		 )`,
		projectID, installationID, repositoryRID,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check repository link: %w", err)
	}
	return exists, nil
}
