package vcs

import "time"

// RepositoryLink is the tenant-aware binding between a VCS repository (owned
// by a global installation) and a Naoki project. This is where the tenant
// finally appears in the model: the installation itself is tenant-agnostic,
// but each link carries the project's OrganizationID so two tenants using the
// same installation never cross streams.
//
// A link is only created after the calling user's OAuth identity proves they
// can see the repo under the given installation (plan 07, step 4). The server
// re-validates against the provider per request — it does not trust a cached
// link for authorisation.
type RepositoryLink struct {
	ID             string
	OrganizationID string
	ProjectID      string
	Provider       ProviderKind
	InstallationID string // FK to vcs_installations.id
	RepoID         int64  // provider-native repo id (stable across renames)
	RepoFullName   string // "owner/name" at link time — UI only; renames update this
	DefaultBranch  string // resolved from the provider at link time; seed default 'main'
	CreatedByUserID string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// InstallationRepo describes one repo visible under an installation, as seen
// by a specific OAuth user. It is never persisted — it's the per-request
// result of GET /user/installations/{id}/repositories filtered by permission
// level. Admin flag mirrors GitHub's `permissions.admin` for the user.
type InstallationRepo struct {
	RepoID        int64
	FullName      string
	DefaultBranch string
	Private       bool
	Admin         bool
}
