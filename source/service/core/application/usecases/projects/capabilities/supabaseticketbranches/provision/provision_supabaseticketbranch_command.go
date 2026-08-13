package provision

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID, AssignmentID string
}
