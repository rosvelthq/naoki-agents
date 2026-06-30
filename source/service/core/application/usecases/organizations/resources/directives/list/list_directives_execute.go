package list

import (
	"context"
	"fmt"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	items, err := u.directives.ListByOrganization(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("list directives: %w", err)
	}
	return Response{Directives: items}, nil
}
