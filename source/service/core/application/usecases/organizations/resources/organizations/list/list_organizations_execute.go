package list

import (
	"context"
	"fmt"

	orgcommand "naokiagents/service/core/application/errors/orgcommand"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AccountID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrAccountIDRequired)
	}
	items, err := uc.orgs.ListByAccount(ctx, cmd.AccountID)
	if err != nil {
		return Response{}, fmt.Errorf("list organizations: %w", err)
	}
	return Response{Items: items}, nil
}
