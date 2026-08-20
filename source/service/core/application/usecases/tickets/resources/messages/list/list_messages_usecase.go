package list

import (
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets     output.TicketRepository
	attachments interfaces.MessageAttachmentsService
}

func NewUseCase(tickets output.TicketRepository, attachments interfaces.MessageAttachmentsService) *UseCase {
	return &UseCase{tickets: tickets, attachments: attachments}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
