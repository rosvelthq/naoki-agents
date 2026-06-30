package list

import "naokiagents/service/core/application/interfaces"

// Command lists existing repo→project links for a project within an
// organization. Organization scoping is enforced in the SQL and also rechecked
// against the project's organization_id here.
type Command struct {
	interfaces.UseCaseBaseCommand
	ProjectID string
}
