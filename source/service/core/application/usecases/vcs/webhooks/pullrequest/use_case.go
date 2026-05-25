// Package pullrequestevent handles GitHub pull_request webhooks (logging only).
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

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.RepoFullName == "" || cmd.PRNumber == 0 {
		return Response{}, fmt.Errorf("repo full name and pr number are required")
	}
	log.Printf("webhook: pull_request action=%s repo=%s pr=%d delivery=%s",
		cmd.Action, cmd.RepoFullName, cmd.PRNumber, cmd.DeliveryID)
	return Response{}, nil
}
