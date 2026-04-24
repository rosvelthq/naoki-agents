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
	if link.OrganizationID == "" || link.ProjectID == "" || link.InstallationID == "" || link.CreatedByUserID == "" {
		return "", errors.New("organization_id, project_id, installation_id and created_by_user_id are required")
	}
	if link.RepoFullName == "" || link.RepoID == 0 {
		return "", errors.New("repo_id and repo_full_name are required")
	}
	defaultBranch := link.DefaultBranch
	if defaultBranch == "" {
		defaultBranch = "main"
	}
	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO vcs_repository_links
		    (organization_id, project_id, provider, installation_id, repo_id, repo_full_name, default_branch, created_by_user_id, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now(), now())
		 RETURNING id`,
		link.OrganizationID, link.ProjectID, string(link.Provider),
		link.InstallationID, link.RepoID, link.RepoFullName, defaultBranch, link.CreatedByUserID,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("create repository link: %w", err)
	}
	return id, nil
}

func (r *Repository) ListByProject(ctx context.Context, organizationID, projectID string) ([]vcs.RepositoryLink, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, organization_id, project_id, provider, installation_id, repo_id, repo_full_name, default_branch, created_by_user_id, created_at, updated_at
		 FROM vcs_repository_links
		 WHERE organization_id = $1 AND project_id = $2
		 ORDER BY created_at`,
		organizationID, projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("list repository links: %w", err)
	}
	defer rows.Close()

	var out []vcs.RepositoryLink
	for rows.Next() {
		var (
			link vcs.RepositoryLink
			prov string
		)
		if err := rows.Scan(
			&link.ID, &link.OrganizationID, &link.ProjectID, &prov,
			&link.InstallationID, &link.RepoID, &link.RepoFullName, &link.DefaultBranch,
			&link.CreatedByUserID, &link.CreatedAt, &link.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan repository link: %w", err)
		}
		link.Provider = vcs.ProviderKind(prov)
		out = append(out, link)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate repository links: %w", err)
	}
	return out, nil
}

func (r *Repository) Remove(ctx context.Context, organizationID, id string) error {
	// organizationID narrows the WHERE so that a caller cannot delete a link
	// outside their tenant even if they guess an id; the caller must already
	// have been authenticated + org-scoped upstream, but defense in depth.
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM vcs_repository_links WHERE id = $1 AND organization_id = $2`,
		id, organizationID,
	)
	if err != nil {
		return fmt.Errorf("delete repository link: %w", err)
	}
	return nil
}

func (r *Repository) ExistsByRepoID(ctx context.Context, projectID, installationID string, repoID int64) (bool, error) {
	var exists bool
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT EXISTS(
		    SELECT 1 FROM vcs_repository_links
		    WHERE project_id = $1 AND installation_id = $2 AND repo_id = $3
		 )`,
		projectID, installationID, repoID,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check repository link: %w", err)
	}
	return exists, nil
}
