package send

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	auth output.AuthProvider
}

func NewUseCase(auth output.AuthProvider) *UseCase {
	return &UseCase{auth: auth}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
