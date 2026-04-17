package output

import (
	"context"

	"naokiagents/service/core/domain/vcs"
)

// VCSRepositoryLinkRepository persists tenant-scoped links between a VCS
// repository and a Naoki project (plan 07, step 5). The tenant finally
// appears here: each link carries organization_id so two tenants using the
// same installation cannot cross streams.
type VCSRepositoryLinkRepository interface {
	// Create inserts a new link. The caller must have validated via OAuth
	// user token that the user can see the repo under this installation.
	Create(ctx context.Context, link vcs.RepositoryLink) (string, error)

	// ListByProject returns all links for a project. Caller must scope by
	// organization_id upstream (the middleware) so unauthorised tenants
	// cannot list another tenant's bindings.
	ListByProject(ctx context.Context, organizationID, projectID string) ([]vcs.RepositoryLink, error)

	// Remove deletes a link. The caller must check tenant scope before
	// invoking this — the repo method accepts organizationID for the
	// underlying SQL filter so it cannot be bypassed by id alone.
	Remove(ctx context.Context, organizationID, id string) error

	// ExistsByRepoID reports whether an identical link already exists
	// (same project + installation + repo id). Used to return a clean
	// "already linked" error before hitting the unique-index violation.
	ExistsByRepoID(ctx context.Context, projectID, installationID string, repoID int64) (bool, error)
}
