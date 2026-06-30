package output

import "context"

// VCSRepositoryLinkLookup resolves organization scope for global VCS repository rows.
type VCSRepositoryLinkLookup interface {
	ListOrganizationIDsByRepositoryID(ctx context.Context, repositoryID string) ([]string, error)
}
