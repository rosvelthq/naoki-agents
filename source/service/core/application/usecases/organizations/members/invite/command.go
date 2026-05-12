package inviteorgmember

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	Email          string
	RoleID         string
}
