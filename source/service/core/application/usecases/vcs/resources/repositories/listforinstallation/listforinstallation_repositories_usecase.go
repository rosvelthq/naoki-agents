package listforinstallation

import (
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

var ErrNoIdentity = interfaces.ErrVCSUserNotConnected

type UseCase struct {
	tokens interfaces.VCSUserTokenService
	client output.VCSUserOAuthClient
}

func NewUseCase(tokens interfaces.VCSUserTokenService, client output.VCSUserOAuthClient) *UseCase {
	return &UseCase{tokens: tokens, client: client}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
