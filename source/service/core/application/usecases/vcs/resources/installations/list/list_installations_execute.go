package list

import (
	"context"
	"errors"
	"fmt"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.UserID == "" {
		return Response{}, errors.New("user id is required")
	}
	token, err := u.tokens.AccessToken(ctx, cmd.UserID)
	if err != nil {
		return Response{}, err
	}

	insts, err := u.client.ListUserInstallations(ctx, token)
	if errors.Is(err, output.ErrVCSUserTokenRejected) {
		return Response{}, ErrNoIdentity
	}
	if err != nil {
		return Response{}, fmt.Errorf("list user installations: %w", err)
	}

	out := make([]Installation, 0, len(insts))
	for _, i := range insts {
		out = append(out, Installation{
			ExternalID:   i.InstallationRID,
			AccountID:    i.AccountRID,
			AccountLogin: i.AccountLogin,
			AccountType:  i.AccountType,
			Status:       i.Status,
		})
	}
	return Response{Installations: out}, nil
}
