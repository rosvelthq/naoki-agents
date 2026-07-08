package delete

import (
	"context"
	"fmt"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.Name == "" {
		return Response{}, fmt.Errorf("mcp server name is required")
	}
	if err := u.repo.Delete(ctx, cmd.Name); err != nil {
		return Response{}, fmt.Errorf("delete mcp server: %w", err)
	}
	return Response{}, nil
}
