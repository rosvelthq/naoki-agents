package verify

import (
	"context"
	"errors"
	"fmt"

	authsession "naokiagents/service/core/application/errors/authsession"
	"naokiagents/service/core/ports/output"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	session, err := uc.auth.VerifyEmailOTP(ctx, cmd.Email, cmd.Code)
	if err != nil {
		if errors.Is(err, output.ErrOTPInvalid) || errors.Is(err, output.ErrOTPRateLimited) {
			return Response{}, err
		}
		return Response{}, fmt.Errorf("verify otp: %w", err)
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
