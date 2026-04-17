// Package pullrequestreviewcommentevent is the dispatch target for GitHub
// `pull_request_review_comment` webhook events. No-op placeholder — IP-195
// and IP-196 will fill in the business logic.
package pullrequestreviewcommentevent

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
	if cmd.RepoFullName == "" || cmd.PRNumber == 0 || cmd.CommentID == 0 {
		return Response{}, fmt.Errorf("repo full name, pr number and comment id are required")
	}
	log.Printf("webhook: pull_request_review_comment action=%s repo=%s pr=%d comment=%d delivery=%s (no-op)",
		cmd.Action, cmd.RepoFullName, cmd.PRNumber, cmd.CommentID, cmd.DeliveryID)
	return Response{}, nil
}
