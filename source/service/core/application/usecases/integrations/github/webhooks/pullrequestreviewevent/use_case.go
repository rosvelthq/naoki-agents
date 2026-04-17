// Package pullrequestreviewevent is the dispatch target for GitHub
// `pull_request_review` webhook events. No-op placeholder — IP-195 and
// IP-198 will fill in the business logic.
package pullrequestreviewevent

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
	log.Printf("webhook: pull_request_review action=%s repo=%s pr=%d state=%s delivery=%s (no-op)",
		cmd.Action, cmd.RepoFullName, cmd.PRNumber, cmd.ReviewState, cmd.DeliveryID)
	return Response{}, nil
}
