package delete

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/ticket"
)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ThreadID == "" {
		return Response{}, fmt.Errorf("threadID is required")
	}

	th, err := h.tickets.GetThreadByID(ctx, cmd.ThreadID)
	if err != nil {
		return Response{}, fmt.Errorf("get thread: %w", err)
	}
	if th == nil {
		return Response{}, fmt.Errorf("%w: thread %s", ticket.ErrNotFound, cmd.ThreadID)
	}
	// The SYSTEM thread is the ticket's canonical thread — never deletable.
	if th.Type == ticket.ThreadSystem {
		return Response{}, fmt.Errorf("the main thread cannot be deleted")
	}

	if err := h.tickets.DeleteThread(ctx, cmd.ThreadID); err != nil {
		return Response{}, fmt.Errorf("delete thread: %w", err)
	}
	return Response{}, nil
}
