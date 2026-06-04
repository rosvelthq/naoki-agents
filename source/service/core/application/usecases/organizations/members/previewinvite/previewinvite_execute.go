package previewinvite

import (
	"context"
	"fmt"

	dominvite "naokiagents/service/core/domain/invite"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AccountID == "" {
		return Response{}, fmt.Errorf("%w", dominvite.ErrAuthRequired)
	}

	it, err := u.invites.LoadPendingForAccount(ctx, cmd.Token, cmd.AccountEmail)
	if err != nil {
		return Response{}, err
	}

	org, err := u.orgs.GetByID(ctx, it.OrganizationID)
	if err != nil {
		return Response{}, fmt.Errorf("get organization: %w", err)
	}
	if org == nil {
		return Response{}, fmt.Errorf("%w", dominvite.ErrNotFound)
	}

	return Response{
		OrganizationName: org.Name,
		Email:            it.Email,
		ExpiresAt:        it.ExpiresAt,
	}, nil
}
