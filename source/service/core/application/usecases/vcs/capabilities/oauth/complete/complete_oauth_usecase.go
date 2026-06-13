package complete

import (
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	signer     output.OAuthStateSigner
	client     output.VCSUserOAuthClient
	identities output.VCSUserIdentityRepository
}

func NewUseCase(
	signer output.OAuthStateSigner,
	client output.VCSUserOAuthClient,
	identities output.VCSUserIdentityRepository,
) *UseCase {
	return &UseCase{signer: signer, client: client, identities: identities}
}

// Execute validates `state`, exchanges `code` for an access token + identity,
// and upserts the user identity. The authenticated caller must match the user
// the state was issued to — otherwise an attacker who intercepted a state
// parameter could bind a fresh OAuth token to someone else's Naoki account.
var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
