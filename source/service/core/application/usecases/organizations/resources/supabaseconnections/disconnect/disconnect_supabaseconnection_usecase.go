package disconnect

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	repository output.SupabaseIntegrationRepository
}

func NewUseCase(repository output.SupabaseIntegrationRepository) *UseCase {
	return &UseCase{repository: repository}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
