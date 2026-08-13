package link

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	repository output.SupabaseIntegrationRepository
	service    interfaces.SupabaseIntegrationService
}

func NewUseCase(repository output.SupabaseIntegrationRepository, service interfaces.SupabaseIntegrationService) *UseCase {
	return &UseCase{repository: repository, service: service}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
