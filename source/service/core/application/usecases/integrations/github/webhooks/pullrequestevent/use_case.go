// Package pullrequestevent is the dispatch target for GitHub `pull_request`
// webhook events. The use case is a no-op placeholder at this stage: the
// handler parses the payload and calls Execute, but the business logic
// (incoming reviews, code-review agent, bidirectional sync) is owned by
// IP-195 / IP-196 / IP-198 and will be filled in there.
package pullrequestevent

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
	if cmd.RepoFullName == "" || cmd.PRNumber == 0 {
		return Response{}, fmt.Errorf("repo full name and pr number are required")
	}
	log.Printf("webhook: pull_request action=%s repo=%s pr=%d delivery=%s (no-op)",
		cmd.Action, cmd.RepoFullName, cmd.PRNumber, cmd.DeliveryID)
	return Response{}, nil
}
