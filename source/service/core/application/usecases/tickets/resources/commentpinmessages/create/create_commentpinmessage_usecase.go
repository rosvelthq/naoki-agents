package create

import (
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets   output.CommentPinRepository
	broadcast interfaces.BroadcastService
}

func NewUseCase(tickets output.CommentPinRepository, broadcast interfaces.BroadcastService) *UseCase {
	if tickets == nil {
		panic("create_commentpinmessage: comment pin repository is required")
	}
	if broadcast == nil {
		panic("create_commentpinmessage: broadcast service is required")
	}
	return &UseCase{tickets: tickets, broadcast: broadcast}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
