package update

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID           string
	IsOrganizationOwner *bool
	RoleID              *string
}
