// Package mergerequest handles GitHub pull_request webhooks (logging only).
package mergerequest

import (
	"naokiagents/service/core/application/interfaces"
)

type UseCase struct{}

func NewUseCase() *UseCase { return &UseCase{} }

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
