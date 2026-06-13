package update

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	prjMembers output.ProjectMemberRepository
	prjRoles   output.ProjectRoleRepository
}

func NewUseCase(
	prjMembers output.ProjectMemberRepository,
	prjRoles output.ProjectRoleRepository,
) *UseCase {
	return &UseCase{prjMembers: prjMembers, prjRoles: prjRoles}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
