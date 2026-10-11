package cancelevaluation

import "naokiagents/service/core/application/interfaces"

type UseCase struct {
	pipeline interfaces.NaokifilePipelineService
}

func NewUseCase(p interfaces.NaokifilePipelineService) *UseCase {
	if p == nil {
		panic("cancel evaluation: pipeline service is required")
	}
	return &UseCase{p}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
