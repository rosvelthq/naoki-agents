// Package issuecommentevent is the dispatch target for GitHub `issue_comment`
// webhook events. No-op placeholder — IP-190 (bidirectional sync) will fill
// in the business logic.
package issuecommentevent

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
	if cmd.RepoFullName == "" || cmd.IssueNumber == 0 || cmd.CommentID == 0 {
		return Response{}, fmt.Errorf("repo full name, issue number and comment id are required")
	}
	log.Printf("webhook: issue_comment action=%s repo=%s issue=%d comment=%d delivery=%s (no-op)",
		cmd.Action, cmd.RepoFullName, cmd.IssueNumber, cmd.CommentID, cmd.DeliveryID)
	return Response{}, nil
}
