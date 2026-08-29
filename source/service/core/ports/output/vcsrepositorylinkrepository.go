package output

import (
	"context"

	"naokiagents/service/core/domain/vcs"
)

// VCSRepositoryLinkRepository persists the join rows binding a Naoki project
// to a vcs.Repository. Organization scoping is enforced upstream by the use-case
// layer resolving project → org.
type VCSRepositoryLinkRepository interface {
	// Create inserts a new link. The caller must have validated via OAuth
	// user token that the user can see the repo under the parent installation
	// and must have already upserted the Repository row.
	Create(ctx context.Context, link vcs.RepositoryLink) (string, error)

	// ListByProject returns the slim join rows for a project. Use this when
	// only audit fields or counting matter; otherwise prefer ListByProjectWithRepo.
	ListByProject(ctx context.Context, projectID string) ([]vcs.RepositoryLink, error)

	// ListByProjectWithRepo joins vcs_repository_links → vcs_repositories and
	// hydrates both halves in one query. Used by topology resolution and
	// listing endpoints that expose repo identity.
	ListByProjectWithRepo(ctx context.Context, projectID string) ([]vcs.RepositoryLinkWithRepo, error)

	// GetByID returns one link row, or (nil, nil) when not found.
	GetByID(ctx context.Context, id string) (*vcs.RepositoryLink, error)

	// Remove deletes a link by id. Organization scoping is enforced upstream.
	Remove(ctx context.Context, id string) error

	// ExistsByProjectAndRepository reports whether a link already exists for
	// the (project, repository) pair. Used to return a clean "already linked"
	// error before hitting the unique-index violation.
	ExistsByProjectAndRepository(ctx context.Context, projectID, repositoryID string) (bool, error)

	// GetProjectIDByRepositoryID returns the project id for the link
	// pointing at this repository. The smoke orchestrator uses it to
	// resolve which project's wsp_variables to materialize for a repo's
	// runtime. Returns "" with no error if the repository is not linked
	// (the orchestrator treats that as "skip — nothing to smoke against").
	GetProjectIDByRepositoryID(ctx context.Context, repositoryID string) (string, error)

	// ListProjectIDsByRepositoryID returns every project linked to repositoryID.
	ListProjectIDsByRepositoryID(ctx context.Context, repositoryID string) ([]string, error)

	// UpdateDefaultBranch sets the default_branch on the link identified by id.
	// Organization scoping is enforced upstream by the use-case layer.
	UpdateDefaultBranch(ctx context.Context, id, branch string) error
	CountByOrganization(ctx context.Context, organizationID string) (int64, error)
}
