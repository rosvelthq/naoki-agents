package bootstrap

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase boots a POSIX workspace environment via [output.EnvironmentsProvider].
type UseCase struct {
	provider output.EnvironmentsProvider
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase wires the bootstrap orchestrator backed by provider.
func NewUseCase(provider output.EnvironmentsProvider) *UseCase {
	return &UseCase{provider: provider}
}
