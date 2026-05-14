package updateorgmember

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID      string
	AccountID           string
	RoleID              *string // set to change role
	IsOrganizationOwner *bool   // set to toggle owner
}
