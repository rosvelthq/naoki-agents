package list

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/library/askuser"
	"naokiagents/service/core/domain/ticket"
)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	msgs, total, err := h.tickets.ListMessages(ctx, cmd.ThreadID, cmd.Offset, cmd.Limit)
	if err != nil {
		return Response{}, fmt.Errorf("list messages: %w", err)
	}
	out := make([]MessageItem, len(msgs))
	for i, m := range msgs {
		kind := string(m.Kind)
		if kind == "" {
			kind = string(ticket.MessageKindProse)
		}
		item := MessageItem{
			ID:              m.ID,
			ParentMessageID: m.ParentMessageID,
			AgentID:         m.AgentID,
			Author:          string(m.Author),
			Message:         m.Message, // human-facing only (no llm_content)
			Kind:            kind,
			ToolCallID:      m.ToolCallID,
			ToolName:        m.ToolName,
			Significance:    string(m.Significance),
			CreatedAt:       m.CreatedAt,
		}
		for _, tc := range m.ToolCalls {
			preview := tc.HumanPreview
			if preview == "" {
				preview = tc.Name
			}
			call := MessageToolCallItem{
				ID:           tc.ToolCallID,
				Name:         tc.Name,
				HumanPreview: preview,
				Position:     tc.Position,
			}
			if inter := askuser.ParseInteraction(tc.Name, tc.Arguments); inter != nil {
				call.Interaction = &MessageInteraction{
					Kind:        inter.Kind,
					Question:    inter.Question,
					Options:     inter.Options,
					AllowCustom: inter.AllowCustom,
				}
			}
			item.ToolCalls = append(item.ToolCalls, call)
		}
		out[i] = item
	}
	return Response{Items: out, Total: total}, nil
}
