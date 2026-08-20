package create

import (
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets     output.TicketRepository
	broadcast   interfaces.BroadcastService
	attachments interfaces.MessageAttachmentsService
}

func NewUseCase(tickets output.TicketRepository, broadcast interfaces.BroadcastService, attachments interfaces.MessageAttachmentsService) *UseCase {
	return &UseCase{tickets: tickets, broadcast: broadcast, attachments: attachments}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
