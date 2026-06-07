package signin

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/authprovision"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	auth      output.AuthProvider
	provision authprovision.Service
}

func NewUseCase(auth output.AuthProvider, provision authprovision.Service) *UseCase {
	return &UseCase{auth: auth, provision: provision}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
