package update

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	directives output.OrgDirectiveRepository
}

func NewUseCase(directives output.OrgDirectiveRepository) *UseCase {
	return &UseCase{directives: directives}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
