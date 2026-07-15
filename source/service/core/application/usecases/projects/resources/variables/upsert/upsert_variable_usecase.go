package upsert

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	projects output.ProjectRepository
	links    output.VCSRepositoryLinkRepository
	vars     output.VariableRepository
}

func NewUseCase(
	projects output.ProjectRepository,
	links output.VCSRepositoryLinkRepository,
	vars output.VariableRepository,
) *UseCase {
	return &UseCase{projects: projects, links: links, vars: vars}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
