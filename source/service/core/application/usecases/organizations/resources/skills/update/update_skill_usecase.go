package update

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	skills output.OrgSkillRepository
}

func NewUseCase(skills output.OrgSkillRepository) *UseCase {
	return &UseCase{skills: skills}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
