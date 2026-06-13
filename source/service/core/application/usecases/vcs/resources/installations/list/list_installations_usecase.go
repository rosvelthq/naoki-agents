package list

import (
	"errors"
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

// ErrNoIdentity is returned when the caller has not yet completed the
// GitHub OAuth (user) flow. The frontend should route them through it.
var ErrNoIdentity = errors.New("user has no linked GitHub identity")

type UseCase struct {
	identities output.VCSUserIdentityRepository
	client     output.VCSUserOAuthClient
}

func NewUseCase(identities output.VCSUserIdentityRepository, client output.VCSUserOAuthClient) *UseCase {
	return &UseCase{identities: identities, client: client}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
