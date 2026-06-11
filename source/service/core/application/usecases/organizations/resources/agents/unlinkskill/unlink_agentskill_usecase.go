package unlinkskill

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	agents output.OrgAgentRepository
}

func NewUseCase(agents output.OrgAgentRepository) *UseCase {
	return &UseCase{agents: agents}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
