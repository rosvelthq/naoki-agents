package completeuseroauth

import (
	"context"
	"errors"
	"fmt"
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/domain/vcs"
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

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.Code == "" {
		return Response{}, errors.New("code is required")
	}
	if cmd.State == "" {
		return Response{}, errors.New("state is required")
	}
	if cmd.AuthenticatedUserID == "" {
		return Response{}, errors.New("authenticated user is required")
	}

	payload, err := u.signer.Verify(ctx, cmd.State)
	if err != nil {
		return Response{}, fmt.Errorf("verify oauth state: %w", err)
	}
	if payload.UserID != cmd.AuthenticatedUserID {
		return Response{}, errors.New("state does not match authenticated user")
	}

	tok, err := u.client.ExchangeCode(ctx, cmd.Code)
	if err != nil {
		return Response{}, fmt.Errorf("exchange oauth code: %w", err)
	}
	if tok.AccessToken == "" || tok.ProviderUserID == 0 {
		return Response{}, errors.New("oauth exchange returned incomplete identity")
	}

	id, err := u.identities.Upsert(ctx, vcs.UserIdentity{
		AccountID:      payload.UserID,
		Provider:       vcs.ProviderGitHub,
		AccountRID:     tok.ProviderUserID,
		Login:          tok.Login,
		AccessToken:    tok.AccessToken,
		Scopes:         tok.Scopes,
		TokenExpiresAt: tok.TokenExpiresAt,
	})
	if err != nil {
		return Response{}, fmt.Errorf("persist user identity: %w", err)
	}

	return Response{
		IdentityID:     id,
		Login:          tok.Login,
		ProviderUserID: tok.ProviderUserID,
		OrganizationID: payload.OrganizationID,
	}, nil
}
