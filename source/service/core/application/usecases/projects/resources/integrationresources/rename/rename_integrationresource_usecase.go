package rename

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	repository output.SupabaseIntegrationRepository
	secretKey  string
}

func NewUseCase(repository output.SupabaseIntegrationRepository, secretKey string) *UseCase {
	return &UseCase{repository: repository, secretKey: secretKey}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
