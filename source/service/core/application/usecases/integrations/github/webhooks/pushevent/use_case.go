// Package pushevent is the dispatch target for GitHub `push` webhook events.
// No-op placeholder — IP-187 will fill in agent-on-branch-push behavior.
package pushevent

import (
	"context"
	"fmt"
	"log"
	"naokiagents/service/core/application/interfaces"
)

type UseCase struct {
	dispatch Dispatcher
}

// NewUseCase returns a push handler. When dispatch is nil, Execute validates and logs synchronously (legacy tests and no-webhook-queue mode).
func NewUseCase(dispatch Dispatcher) *UseCase {
	return &UseCase{dispatch: dispatch}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.RepoFullName == "" || cmd.Ref == "" {
		return Response{}, fmt.Errorf("repo full name and ref are required")
	}
	if u.dispatch == nil {
		log.Printf("webhook: push repo=%s ref=%s head=%s forced=%v delivery=%s (no-op)",
			cmd.RepoFullName, cmd.Ref, cmd.HeadSHA, cmd.Forced, cmd.DeliveryID)
		return Response{}, nil
	}
	if err := u.dispatch.Dispatch(ctx, cmd); err != nil {
		return Response{}, err
	}
	return Response{}, nil
}
