package mergereview

import (
	"context"
	"fmt"
	"log"
)

func (u *UseCase) Execute(_ context.Context, cmd Command) (Response, error) {
	if cmd.RepoFullName == "" || cmd.PRNumber == 0 {
		return Response{}, fmt.Errorf("repo full name and pr number are required")
	}
	log.Printf("webhook: pull_request_review action=%s repo=%s pr=%d state=%s delivery=%s (no-op)",
		cmd.Action, cmd.RepoFullName, cmd.PRNumber, cmd.ReviewState, cmd.DeliveryID)
	return Response{}, nil
}
