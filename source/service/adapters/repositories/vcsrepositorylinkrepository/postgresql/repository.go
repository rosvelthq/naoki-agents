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

var _ output.VCSRepositoryLinkRepository = (*Repository)(nil)

type Repository struct {
	pg  *postgresql.Client
	org input.CurrentOrganization
}

func NewRepository(pg *postgresql.Client, org input.CurrentOrganization) *Repository {
	return &Repository{pg: pg, org: org}
}

func (r *Repository) Create(ctx context.Context, link vcs.RepositoryLink) (string, error) {
	if link.ProjectID == "" || link.RepositoryID == "" || link.CreatedByUserID == "" {
		return "", errors.New("project_id, repository_id and created_by_user_id are required")
	}
	branch := link.DefaultBranch
	if branch == "" {
		branch = "main"
	}

	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO vcs_links
		    (organization_id, project_id, repository_id, default_branch, created_by_user_id, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, now(), now())
		 RETURNING id`,
		r.org.ID(), link.ProjectID, link.RepositoryID, branch, link.CreatedByUserID,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("create repository link: %w", err)
	}
	return id, nil
}

func (r *Repository) ListByProject(ctx context.Context, projectID string) ([]vcs.RepositoryLink, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, organization_id, project_id, repository_id, default_branch, created_by_user_id, created_at, updated_at
		 FROM vcs_links
		 WHERE organization_id = $1 AND project_id = $2
		 ORDER BY created_at`,
		r.org.ID(), projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("list repository links: %w", err)
	}
	defer rows.Close()

	var out []vcs.RepositoryLink
	for rows.Next() {
		var link vcs.RepositoryLink
		if err := rows.Scan(
			&link.ID, &link.OrganizationID, &link.ProjectID, &link.RepositoryID, &link.DefaultBranch,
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

func (r *Repository) ListByProjectWithRepo(ctx context.Context, projectID string) ([]vcs.RepositoryLinkWithRepo, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT
		    l.id, l.organization_id, l.project_id, l.repository_id, l.default_branch, l.created_by_user_id, l.created_at, l.updated_at,
		    r.id, r.installation_id, i.installation_rid, r.repository_rid, r.full_name, r.created_at, r.updated_at
		 FROM vcs_links l
		 JOIN vcs_repositories r ON r.id = l.repository_id
		 JOIN vcs_installations i ON i.id = r.installation_id
		 WHERE l.organization_id = $1 AND l.project_id = $2
		 ORDER BY l.created_at`,
		r.org.ID(), projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("list repository links with repo: %w", err)
	}
	defer rows.Close()

	var out []vcs.RepositoryLinkWithRepo
	for rows.Next() {
		var row vcs.RepositoryLinkWithRepo
		if err := rows.Scan(
			&row.Link.ID, &row.Link.OrganizationID, &row.Link.ProjectID, &row.Link.RepositoryID, &row.Link.DefaultBranch,
			&row.Link.CreatedByUserID, &row.Link.CreatedAt, &row.Link.UpdatedAt,
			&row.Repository.ID, &row.Repository.InstallationID, &row.Repository.InstallationRID,
			&row.Repository.RepositoryRID, &row.Repository.FullName,
			&row.Repository.CreatedAt, &row.Repository.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan repository link with repo: %w", err)
		}
		// DefaultBranch lives on the link; hydrate the repo convenience field
		// for consumers that only hold Repository (e.g. AggregateDeclared → .env.example).
		row.Repository.DefaultBranch = row.Link.DefaultBranch
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate repository links with repo: %w", err)
	}
	return out, nil
}

func (r *Repository) GetByID(ctx context.Context, id string) (*vcs.RepositoryLink, error) {
	var link vcs.RepositoryLink
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, organization_id, project_id, repository_id, default_branch, created_by_user_id, created_at, updated_at
		 FROM vcs_links WHERE id = $1 AND organization_id = $2`,
		id, r.org.ID(),
	).Scan(
		&link.ID, &link.OrganizationID, &link.ProjectID, &link.RepositoryID, &link.DefaultBranch,
		&link.CreatedByUserID, &link.CreatedAt, &link.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get repository link: %w", err)
	}
	return &link, nil
}

func (r *Repository) Remove(ctx context.Context, id string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM vcs_links WHERE id = $1 AND organization_id = $2`,
		id, r.org.ID(),
	)
	if err != nil {
		return fmt.Errorf("delete repository link: %w", err)
	}
	return nil
}

func (r *Repository) GetProjectIDByRepositoryID(ctx context.Context, repositoryID string) (string, error) {
	if repositoryID == "" {
		return "", errors.New("repository_id is required")
	}
	var projectID string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT project_id FROM vcs_links
		 WHERE organization_id = $1 AND repository_id = $2
		 ORDER BY created_at
		 LIMIT 1`,
		r.org.ID(), repositoryID,
	).Scan(&projectID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", fmt.Errorf("get project id by repository id: %w", err)
	}
	return projectID, nil
}

func (r *Repository) ListProjectIDsByRepositoryID(ctx context.Context, repositoryID string) ([]string, error) {
	if repositoryID == "" {
		return nil, errors.New("repository_id is required")
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT DISTINCT project_id FROM vcs_links
		 WHERE organization_id = $1 AND repository_id = $2
		 ORDER BY project_id`,
		r.org.ID(), repositoryID,
	)
	if err != nil {
		return nil, fmt.Errorf("list project ids by repository id: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var projectID string
		if err := rows.Scan(&projectID); err != nil {
			return nil, fmt.Errorf("scan project id: %w", err)
		}
		out = append(out, projectID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list project ids by repository id: rows: %w", err)
	}
	return out, nil
}

func (r *Repository) UpdateDefaultBranch(ctx context.Context, id, branch string) error {
	if id == "" || branch == "" {
		return errors.New("id and branch are required")
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE vcs_links SET default_branch = $1, updated_at = now()
		 WHERE id = $2 AND organization_id = $3`,
		branch, id, r.org.ID(),
	)
	if err != nil {
		return fmt.Errorf("update default branch: %w", err)
	}
	return nil
}

func (r *Repository) ExistsByProjectAndRepository(ctx context.Context, projectID, repositoryID string) (bool, error) {
	var exists bool
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT EXISTS(
		    SELECT 1 FROM vcs_links
		    WHERE organization_id = $1 AND project_id = $2 AND repository_id = $3
		 )`,
		r.org.ID(), projectID, repositoryID,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check repository link: %w", err)
	}
	return exists, nil
}
