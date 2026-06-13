package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase returns secret metadata only — never cleartext. The vault's
// Resolve path is the only code path that exposes values, and it is
// reserved for the runtime resolver at job start.
type UseCase struct {
	projects output.ProjectRepository
	vault    output.ProjectSecretVault
}

func NewUseCase(projects output.ProjectRepository, vault output.ProjectSecretVault) *UseCase {
	return &UseCase{projects: projects, vault: vault}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
