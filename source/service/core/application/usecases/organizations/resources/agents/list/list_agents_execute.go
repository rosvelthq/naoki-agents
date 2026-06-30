package list

import (
	"context"
	"fmt"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	items, err := u.agents.ListByOrganization(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("list agents: %w", err)
	}
	return Response{Agents: items}, nil
}
