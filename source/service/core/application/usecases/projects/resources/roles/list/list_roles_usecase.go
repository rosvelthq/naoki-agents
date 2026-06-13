package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	prjRoles output.ProjectRoleRepository
}

func NewUseCase(prjRoles output.ProjectRoleRepository) *UseCase {
	return &UseCase{prjRoles: prjRoles}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
