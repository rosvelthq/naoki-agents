package update

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID      string
	AccountID           string
	IsOrganizationOwner *bool
	RoleID              *string
}
