package list

import (
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

// ErrNoIdentity is returned when the caller has not yet completed the
// GitHub OAuth (user) flow. The frontend should route them through it.
var ErrNoIdentity = interfaces.ErrVCSUserNotConnected

type UseCase struct {
	tokens interfaces.VCSUserTokenService
	client output.VCSUserOAuthClient
}

func NewUseCase(tokens interfaces.VCSUserTokenService, client output.VCSUserOAuthClient) *UseCase {
	return &UseCase{tokens: tokens, client: client}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
