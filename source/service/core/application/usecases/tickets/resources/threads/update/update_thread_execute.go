package update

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

	if cmd.Name != nil {
		th.Name = *cmd.Name
	}
	if cmd.ClearAgent {
		th.AssignedAgentID = nil
	} else if cmd.AssignedAgentID != nil {
		th.AssignedAgentID = cmd.AssignedAgentID
	}
	if err := h.tickets.UpdateThread(ctx, *th); err != nil {
		return Response{}, fmt.Errorf("update thread: %w", err)
	}

	// Replace the member set when provided: diff against current assignees.
	if cmd.MemberIDs != nil {
		current, err := h.tickets.ListThreadMemberAccountIDs(ctx, cmd.ThreadID)
		if err != nil {
			return Response{}, fmt.Errorf("list thread members: %w", err)
		}
		want := map[string]struct{}{}
		for _, id := range *cmd.MemberIDs {
			if id != "" {
				want[id] = struct{}{}
			}
		}
		have := map[string]struct{}{}
		for _, id := range current {
			have[id] = struct{}{}
		}
		for id := range want {
			if _, ok := have[id]; !ok {
				if err := h.tickets.AddThreadMember(ctx, cmd.ThreadID, id); err != nil {
					return Response{}, fmt.Errorf("add thread member: %w", err)
				}
			}
		}
		for id := range have {
			if _, ok := want[id]; !ok {
				if err := h.tickets.RemoveThreadMember(ctx, cmd.ThreadID, id); err != nil {
					return Response{}, fmt.Errorf("remove thread member: %w", err)
				}
			}
		}
	}

	return Response{}, nil
}
