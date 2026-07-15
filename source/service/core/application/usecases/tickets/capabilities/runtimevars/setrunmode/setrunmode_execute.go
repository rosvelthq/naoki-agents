package setrunmode

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/domain/variable"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	mode, err := variable.ParseRunMode(cmd.RunMode)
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
	tk.ActiveRunMode = string(mode)
	tk.UpdatedAt = time.Now()
	if err := u.tickets.Update(ctx, *tk); err != nil {
		return Response{}, fmt.Errorf("update ticket: %w", err)
	}
	return Response{TicketID: tk.ID, RunMode: string(mode)}, nil
}
