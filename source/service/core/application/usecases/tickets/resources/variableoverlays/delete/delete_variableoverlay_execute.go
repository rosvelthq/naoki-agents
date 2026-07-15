package delete

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/variable"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	target, err := variable.ParseValueTarget(cmd.ValueTarget)
	if err != nil {
		return Response{}, err
	}
	tk, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if tk == nil {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}
	if err := u.overlays.Delete(ctx, tk.ID, cmd.RepositoryID, cmd.Name, target); err != nil {
		return Response{}, fmt.Errorf("delete overlay: %w", err)
	}
	return Response{}, nil
}
