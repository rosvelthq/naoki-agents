package linkrepository

import "naokiagents/service/core/application/interfaces"

// Command creates a repo→project link in a tenant. Authority comes entirely
// from the server side: the use case verifies (1) the project belongs to
// OrganizationID, and (2) the repo is visible to UserID under
// ExternalInstallationID via their live GitHub OAuth token. None of the
// identifying fields below (repo id, installation id) can be forged.
//
// RequireAdmin is a policy knob: if true, the caller must have admin on the
// repo (plan 07 step 4 recommendation). Defaults false at the HTTP layer
// while roles are not modelled in Naoki.
type Command struct {
	interfaces.UseCaseBaseCommand
	UserID                 string
	OrganizationID         string
	ProjectID              string
	ExternalInstallationID string
	RepoID                 int64
	RequireAdmin           bool
}
