package provision

import "naokiagents/service/core/application/interfaces"

type UseCase struct {
	service interfaces.SupabaseIntegrationService
}

func NewUseCase(service interfaces.SupabaseIntegrationService) *UseCase {
	return &UseCase{service: service}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
