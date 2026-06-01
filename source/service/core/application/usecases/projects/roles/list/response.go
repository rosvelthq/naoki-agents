package listprojectroles

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/project"
)

type RoleWithPermissions struct {
	Role        project.Role
	Permissions []project.Permission
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Roles []RoleWithPermissions
}
