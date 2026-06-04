package cancelinvite

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	InviteID       string
}
