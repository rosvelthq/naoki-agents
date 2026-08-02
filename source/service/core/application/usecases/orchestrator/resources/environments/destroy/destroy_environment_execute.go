package destroy

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
)

// Execute accepts the destroy and hands it to the teardown worker. Removing the
// infrastructure outlives an inbound request, so waiting for it here would let a client
// or load balancer timeout abandon the environment half torn down.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.EnvironmentID == "" {
		return Response{}, fmt.Errorf("destroy_environment: id is required")
	}
	res, err := u.lifecycle.RequestTeardown(ctx, interfaces.EnvironmentTeardownRequest{
		EnvironmentID: cmd.EnvironmentID,
	})
	if err != nil {
		return Response{}, err
	}
	return Response{ID: res.EnvironmentID, Status: res.Status}, nil
}
