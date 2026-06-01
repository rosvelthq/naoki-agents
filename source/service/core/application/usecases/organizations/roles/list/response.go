package listorgroles

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/organization"
)

type RoleWithPermissions struct {
	Role        organization.Role
	Permissions []organization.Permission
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Roles []RoleWithPermissions
}
