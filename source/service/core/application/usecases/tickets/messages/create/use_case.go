package create

import (
	"context"
	"fmt"
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets output.TicketRepository
}

func NewUseCase(tickets output.TicketRepository) *UseCase {
	return &UseCase{tickets: tickets}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	msg := ticket.Message{
		ThreadID:  cmd.ThreadID,
		AccountID: &cmd.AccountID,
		Author:    ticket.AuthorUser,
		Message:   cmd.Message,
	}
	id, err := h.tickets.CreateMessage(ctx, msg)
	if err != nil {
		return Response{}, fmt.Errorf("create message: %w", err)
	}
	return Response{ID: id}, nil
}
