package vcs

import "time"

// RepositoryLink is the tenant-aware binding between a provider repository
// (under an installation) and a Naoki project. The link row is denormalized:
// full_name and default_branch are stored directly so resolving topology for
// a job is a single query. Provider lives on the referenced Installation; org
// scoping is enforced upstream by the use-case layer resolving project → org.
//
// A link is only created after the calling user's OAuth identity proves they
// can see the repo under the given installation (plan 07, step 4). The server
// re-validates against the provider per request — it does not trust a cached
// link for authorisation.
type RepositoryLink struct {
	ID              string
	ProjectID       string
	InstallationID  string
	RepositoryRID   int64
	FullName        string
	DefaultBranch   string
	CreatedByUserID string
	CreatedAt       time.Time
	UpdatedAt       time.Time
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
