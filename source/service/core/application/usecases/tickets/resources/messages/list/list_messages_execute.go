package list

import (
	"context"
	"fmt"
)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	msgs, total, err := h.tickets.ListMessages(ctx, cmd.ThreadID, cmd.Offset, cmd.Limit)
	if err != nil {
		return Response{}, fmt.Errorf("list messages: %w", err)
	}
	out := make([]MessageItem, len(msgs))
	for i, m := range msgs {
		out[i] = MessageItem{
			ID:              m.ID,
			ParentMessageID: m.ParentMessageID,
			AgentID:         m.AgentID,
			Author:          string(m.Author),
			Message:         m.Message,
			CreatedAt:       m.CreatedAt,
		}
	}
	return Response{Items: out, Total: total}, nil
}
