package rename

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	ProjectID      string
	ResourceID     string
	Slug           string
}
