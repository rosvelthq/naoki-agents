package list

import (
	"context"
	"fmt"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {

	invitations, err := uc.tokens.ListPendingByOrganization(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("list pending invites: %w", err)
	}

	return Response{Invitations: invitations}, nil
}
