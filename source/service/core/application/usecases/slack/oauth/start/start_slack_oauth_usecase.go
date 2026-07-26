package start

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

const (
	stateTTL   = 15 * time.Minute
	nonceBytes = 16
)

type UseCase struct {
	client output.SlackOAuthClient
	signer output.OAuthStateSigner
	now    func() time.Time
}

func NewUseCase(client output.SlackOAuthClient, signer output.OAuthStateSigner) *UseCase {
	return &UseCase{client: client, signer: signer, now: time.Now}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
