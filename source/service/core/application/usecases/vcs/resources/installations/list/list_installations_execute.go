package list

import (
	"context"
	"errors"
	"fmt"
	"naokiagents/service/core/domain/vcs"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.UserID == "" {
		return Response{}, errors.New("user id is required")
	}
	ident, err := u.identities.GetByAccount(ctx, cmd.UserID, vcs.ProviderGitHub)
	if err != nil {
		return Response{}, fmt.Errorf("load identity: %w", err)
	}
	if ident == nil {
		return Response{}, ErrNoIdentity
	}

	insts, err := u.client.ListUserInstallations(ctx, ident.AccessToken)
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
