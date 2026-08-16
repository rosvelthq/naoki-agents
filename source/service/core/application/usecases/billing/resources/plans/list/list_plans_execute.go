package list

import (
	"context"
	"fmt"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	plans, err := u.plans.ListPublicActive(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("list billing plans: %w", err)
	}
	return Response{Plans: plans}, nil
}
