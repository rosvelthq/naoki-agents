package complete

import (
	"context"
	"errors"
	"fmt"
	"naokiagents/service/core/domain/vcs"
)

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

		RefreshToken:          tok.RefreshToken,
		RefreshTokenExpiresAt: tok.RefreshTokenExpiresAt,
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
