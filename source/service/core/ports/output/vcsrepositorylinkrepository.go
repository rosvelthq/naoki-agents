package output

import (
	"context"

	"naokiagents/service/core/domain/vcs"
)

// VCSRepositoryLinkRepository persists the denormalized link rows binding a
// provider repository (under an installation) to a Naoki project. Tenant
// scoping is enforced upstream by the use-case layer resolving project → org.
type VCSRepositoryLinkRepository interface {
	// Create inserts a new link. The caller must have validated via OAuth
	// user token that the user can see the repo under the parent installation.
	Create(ctx context.Context, link vcs.RepositoryLink) (string, error)

	// ListByProject returns all links for a project. Tenant scoping is
	// enforced upstream (the use case resolves project → org first).
	ListByProject(ctx context.Context, projectID string) ([]vcs.RepositoryLink, error)

	// Remove deletes a link by id. Tenant scoping is enforced upstream.
	Remove(ctx context.Context, id string) error

	// ExistsByRepository reports whether a link already exists for the
	// (project, installation, repository) triple. Used to return a clean
	// "already linked" error before hitting the unique-index violation.
	ExistsByRepository(ctx context.Context, projectID, installationID string, repositoryRID int64) (bool, error)
}
