package linkskill

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	agents output.OrgAgentRepository
	skills output.OrgSkillRepository
}

func NewUseCase(agents output.OrgAgentRepository, skills output.OrgSkillRepository) *UseCase {
	return &UseCase{agents: agents, skills: skills}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
