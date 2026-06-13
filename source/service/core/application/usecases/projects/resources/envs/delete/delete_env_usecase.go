package delete

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	projects output.ProjectRepository
	envs     output.ProjectEnvRepository
}

func NewUseCase(projects output.ProjectRepository, envs output.ProjectEnvRepository) *UseCase {
	return &UseCase{projects: projects, envs: envs}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
