package complete

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	signer       output.OAuthStateSigner
	client       output.SlackOAuthClient
	integrations output.SlackIntegrationRepository
}

func NewUseCase(
	signer output.OAuthStateSigner,
	client output.SlackOAuthClient,
	integrations output.SlackIntegrationRepository,
) *UseCase {
	return &UseCase{signer: signer, client: client, integrations: integrations}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
