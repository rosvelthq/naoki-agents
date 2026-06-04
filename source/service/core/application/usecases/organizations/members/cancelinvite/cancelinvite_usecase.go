package cancelinvite

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tokens output.InviteTokenRepository
}

func NewUseCase(tokens output.InviteTokenRepository) *UseCase {
	return &UseCase{tokens: tokens}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
