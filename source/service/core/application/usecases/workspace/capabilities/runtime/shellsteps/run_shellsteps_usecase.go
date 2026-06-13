package shellsteps

import (
	"naokiagents/service/core/application/interfaces"
)

// UseCase runs sequential POSIX shell steps via [output.Environment.Exec] (/bin/sh -c …).
type UseCase struct{}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase returns a stateless shell-steps runner.
func NewUseCase() *UseCase {
	return &UseCase{}
}
