package declared_requirements

import "naokiagents/service/core/application/interfaces"

// Command requests the aggregated declared-requirements view for a
// project. Tenant scoping is enforced via OrganizationID.
type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	ProjectID      string
}
