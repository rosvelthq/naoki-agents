package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	projects output.ProjectRepository
	bindings output.ActionBindingRepository
}

func NewUseCase(projects output.ProjectRepository, bindings output.ActionBindingRepository) *UseCase {
	if projects == nil {
		panic("list actionbindings: ProjectRepository is required")
	}
	if bindings == nil {
		panic("list actionbindings: ActionBindingRepository is required")
	}
	return &UseCase{projects: projects, bindings: bindings}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
