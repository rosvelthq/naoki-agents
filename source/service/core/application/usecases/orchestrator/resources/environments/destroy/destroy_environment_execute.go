package destroy

import (
	"context"
	"fmt"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.EnvironmentID == "" {
		return Response{}, fmt.Errorf("destroy_environment: id is required")
	}
	res, err := u.lifecycle.Teardown(ctx, cmd.EnvironmentID)
	if err != nil {
		return Response{}, err
	}
	return Response{ID: res.EnvironmentID, Status: res.Status}, nil
}
