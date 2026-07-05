package destroy

import (
	"naokiagents/service/core/application/interfaces"
)

type UseCase struct {
	lifecycle interfaces.EnvironmentLifecycleService
}

func NewUseCase(lifecycle interfaces.EnvironmentLifecycleService) *UseCase {
	if lifecycle == nil {
		panic("destroy_environment: environment lifecycle service is required")
	}
	return &UseCase{lifecycle: lifecycle}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
