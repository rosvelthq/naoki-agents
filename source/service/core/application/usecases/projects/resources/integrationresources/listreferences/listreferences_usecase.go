package listreferences

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	resources  output.IntegrationResourceRepository
	repository output.SupabaseIntegrationRepository
}

func NewUseCase(resources output.IntegrationResourceRepository, repository output.SupabaseIntegrationRepository) *UseCase {
	return &UseCase{resources: resources, repository: repository}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
