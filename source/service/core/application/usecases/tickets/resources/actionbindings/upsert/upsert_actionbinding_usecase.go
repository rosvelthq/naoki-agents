package upsert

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
		panic("upsert actionbinding: ProjectRepository is required")
	}
	if bindings == nil {
		panic("upsert actionbinding: ActionBindingRepository is required")
	}
	return &UseCase{projects: projects, bindings: bindings}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
