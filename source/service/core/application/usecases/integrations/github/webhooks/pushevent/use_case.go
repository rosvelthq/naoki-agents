// Package pushevent is the dispatch target for GitHub `push` webhook events.
// No-op placeholder — IP-187 will fill in agent-on-branch-push behavior.
package pushevent

import (
	"context"
	"fmt"
	"log"
	"naokiagents/service/core/application/interfaces"
)

type UseCase struct{}

func NewUseCase() *UseCase { return &UseCase{} }

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (u *UseCase) Execute(_ context.Context, cmd Command) (Response, error) {
	if cmd.RepoFullName == "" || cmd.Ref == "" {
		return Response{}, fmt.Errorf("repo full name and ref are required")
	}
	log.Printf("webhook: push repo=%s ref=%s head=%s forced=%v delivery=%s (no-op)",
		cmd.RepoFullName, cmd.Ref, cmd.HeadSHA, cmd.Forced, cmd.DeliveryID)
	return Response{}, nil
}
