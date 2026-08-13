package upsert

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	projects  output.ProjectRepository
	links     output.VCSRepositoryLinkRepository
	vars      output.VariableRepository
	resources output.IntegrationResourceRepository
}

func NewUseCase(
	projects output.ProjectRepository,
	links output.VCSRepositoryLinkRepository,
	vars output.VariableRepository,
	resources ...output.IntegrationResourceRepository,
) *UseCase {
	var resourceRepo output.IntegrationResourceRepository
	if len(resources) > 0 {
		resourceRepo = resources[0]
	}
	return &UseCase{projects: projects, links: links, vars: vars, resources: resourceRepo}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
