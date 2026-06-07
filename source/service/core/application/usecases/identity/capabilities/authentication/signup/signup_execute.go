package signup

import (
	"context"
	"fmt"

	authsession "naokiagents/service/core/application/errors/authsession"
	"naokiagents/service/core/domain/auth"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	session, err := uc.auth.Signup(ctx, auth.Credentials{
		Email:    cmd.Email,
		Password: cmd.Password,
	})
	if err != nil {
		return Response{}, fmt.Errorf("%w: %w", authsession.ErrInvalidCredentials, err)
	}

	res, err := uc.provision.FinalizeSession(ctx, session)
	if err != nil {
		return Response{}, fmt.Errorf("%w: %w", authsession.ErrProvisionFailed, err)
	}

	return Response{
		AccessToken:  res.AccessToken,
		RefreshToken: res.RefreshToken,
		ExpiresIn:    res.ExpiresIn,
		AccountID:    res.AccountID,
	}, nil
}
