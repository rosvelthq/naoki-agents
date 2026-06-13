package remove

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	prjMembers output.ProjectMemberRepository
}

func NewUseCase(prjMembers output.ProjectMemberRepository) *UseCase {
	return &UseCase{prjMembers: prjMembers}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
