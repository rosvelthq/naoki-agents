package list

import (
	"context"
	"fmt"

	orgcommand "naokiagents/service/core/application/errors/orgcommand"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrOrganizationIDRequired)
	}

	invitations, err := uc.tokens.ListPendingByOrganization(ctx, cmd.OrganizationID)
	if err != nil {
		return Response{}, fmt.Errorf("list pending invites: %w", err)
	}

	return Response{Invitations: invitations}, nil
}
