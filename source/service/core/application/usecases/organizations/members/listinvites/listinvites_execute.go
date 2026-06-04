package listinvites

import (
	"context"
	"fmt"

	dominvite "naokiagents/service/core/domain/invite"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, fmt.Errorf("%w", dominvite.ErrOrganizationIDRequired)
	}

	invitations, err := u.tokens.ListPendingByOrganization(ctx, cmd.OrganizationID)
	if err != nil {
		return Response{}, fmt.Errorf("list pending invites: %w", err)
	}

	return Response{Invitations: invitations}, nil
}
