package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	evaluations output.NaokifileEvaluationRepository
}

func NewUseCase(e output.NaokifileEvaluationRepository) *UseCase {
	if e == nil {
		panic("list evaluations: repository is required")
	}
	return &UseCase{e}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
