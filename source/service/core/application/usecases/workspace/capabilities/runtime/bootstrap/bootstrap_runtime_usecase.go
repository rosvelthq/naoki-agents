package bootstrap

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output/pod"
)

// UseCase boots a POSIX workspace environment via [pod.Driver].
type UseCase struct {
	provider pod.Driver
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase wires the bootstrap orchestrator backed by provider.
func NewUseCase(provider pod.Driver) *UseCase {
	return &UseCase{provider: provider}
}
