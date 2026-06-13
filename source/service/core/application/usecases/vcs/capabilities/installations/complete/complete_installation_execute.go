package complete

import (
	"context"
	"errors"
	"fmt"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.State == "" {
		return Response{}, errors.New("state is required")
	}
	if cmd.ExternalID == "" {
		return Response{}, errors.New("installation_id is required")
	}
	if cmd.AuthenticatedUserID == "" {
		return Response{}, errors.New("authenticated user is required")
	}

	payload, err := u.signer.Verify(ctx, cmd.State)
	if err != nil {
		return Response{}, fmt.Errorf("verify state: %w", err)
	}
	if payload.UserID != cmd.AuthenticatedUserID {
		return Response{}, errors.New("state does not match authenticated user")
	}

	info, err := u.appClient.GetInstallation(ctx, cmd.ExternalID)
	if err != nil {
		return Response{}, fmt.Errorf("fetch installation: %w", err)
	}

	userID := payload.UserID
	info.InstalledByUserID = &userID

	id, err := u.installations.Upsert(ctx, *info)
	if err != nil {
		return Response{}, fmt.Errorf("persist installation: %w", err)
	}

	return Response{
		InstallationID: id,
		Provider:       string(info.Provider),
		ExternalID:     info.InstallationRID,
		AccountLogin:   info.AccountLogin,
		AccountType:    info.AccountType,
		Status:         info.Status,
	}, nil
}
