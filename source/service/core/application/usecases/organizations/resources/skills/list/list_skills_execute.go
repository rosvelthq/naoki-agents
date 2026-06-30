package list

import (
	"context"
	"fmt"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	items, err := u.skills.ListByOrganization(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("list skills: %w", err)
	}
	return Response{Skills: items}, nil
}
