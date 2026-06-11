package update

import (
	"naokiagents/service/core/application/interfaces"
	domorganization "naokiagents/service/core/domain/organization"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	AgentID        string
	Name           *string
	Description    *string
	Status         *domorganization.AgentStatus
}
