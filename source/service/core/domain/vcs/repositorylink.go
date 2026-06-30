package vcs

import "time"

// RepositoryLink is the binding between a Naoki project and a Repository.
// It is a pure join: identity of the repo lives on Repository; organization scoping
// is enforced via organization_id on the link and composite FK to prj_projects.
//
// A link is only created after the calling user's OAuth identity proves they
// can see the repo under the parent installation (plan 07, step 4). The
// server re-validates against the provider per request — it does not trust a
// cached link for authorisation.
type RepositoryLink struct {
	ID              string
	OrganizationID  string
	ProjectID       string
	RepositoryID string
	// DefaultBranch is the working branch this link tracks (e.g. "main").
	// Authoritative location for the per-link branch concern; the value on
	// vcs.Repository is a hydrated convenience read via JOIN.
	DefaultBranch   string
	CreatedByUserID string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// RepositoryLinkWithRepo is the joined view returned by listing paths that
// need both the link audit fields and the underlying Repository identity in
// a single query. Mutation paths use the slim RepositoryLink.
type RepositoryLinkWithRepo struct {
	Link       RepositoryLink
	Repository Repository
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
