package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

type UseCase struct {
	projects   output.ProjectRepository
	actionRuns output.ActionRunRepository
}

func NewUseCase(projects output.ProjectRepository, actionRuns output.ActionRunRepository) *UseCase {
	if projects == nil {
		panic("list actionruns: ProjectRepository is required")
	}
	if actionRuns == nil {
		panic("list actionruns: ActionRunRepository is required")
	}
	return &UseCase{projects: projects, actionRuns: actionRuns}
}
