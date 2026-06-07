package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgRoles output.OrgRoleRepository
}

func NewUseCase(orgRoles output.OrgRoleRepository) *UseCase {
	return &UseCase{orgRoles: orgRoles}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
