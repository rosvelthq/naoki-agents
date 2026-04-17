package remove

import (
	"context"
	"fmt"
	"naokiagents/service/core/application/interfaces"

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
	// NOTE: RelationID-only access — ownership verification requires a
	// GetRelation port method (not yet available). Add the check when the
	// port is extended.
	if err := h.tickets.RemoveRelation(ctx, cmd.RelationID); err != nil {
		return Response{}, fmt.Errorf("remove relation: %w", err)
	}
	return Response{}, nil
}
