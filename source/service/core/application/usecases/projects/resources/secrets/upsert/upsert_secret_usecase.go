package upsert

import (
	"regexp"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

var nameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type UseCase struct {
	projects output.ProjectRepository
	vault    output.ProjectSecretVault
}

func NewUseCase(projects output.ProjectRepository, vault output.ProjectSecretVault) *UseCase {
	return &UseCase{projects: projects, vault: vault}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
