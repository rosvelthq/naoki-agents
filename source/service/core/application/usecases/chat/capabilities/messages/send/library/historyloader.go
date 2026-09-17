package library

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/chat"
	"naokiagents/service/core/domain/thread"
	"naokiagents/service/core/ports/output"
)

func MessagesToLLM(ctx context.Context, rows []chat.Message, attachments interfaces.MessageAttachmentsService, model string) ([]output.LLMMessage, error) {
	out := make([]output.LLMMessage, 0, len(rows))
	for _, row := range rows {
		msg, err := MessageToLLM(ctx, row, attachments, model)
		if err != nil {
			return nil, err
		}
		out = append(out, msg)
	}
	return out, nil
}

func MessageToLLM(ctx context.Context, row chat.Message, attachments interfaces.MessageAttachmentsService, model string) (output.LLMMessage, error) {
	switch row.Role {
	case chat.RoleUser:
		var c chat.UserContent
		if err := json.Unmarshal(row.Content, &c); err != nil {
			return output.LLMMessage{}, fmt.Errorf("decode user chat content: %w", err)
		}
		msg := output.LLMMessage{Role: output.LLMRoleUser, Content: c.Text}
		if attachments != nil && len(c.Attachments) > 0 {
			threadAtts := make([]thread.MessageAttachment, len(c.Attachments))
			for i, a := range c.Attachments {
				threadAtts[i] = thread.MessageAttachment{
					ObjectID:    a.ObjectID,
					ContentType: a.ContentType,
					Purpose:     a.Purpose,
					Position:    i,
				}
			}
			if err := attachments.ApplyToUserMessage(ctx, &msg, threadAtts, model); err != nil {
				return output.LLMMessage{}, err
			}
		}
		return msg, nil
	case chat.RoleAssistant:
		var c chat.AssistantContent
		if err := json.Unmarshal(row.Content, &c); err != nil {
			return output.LLMMessage{}, fmt.Errorf("decode assistant chat content: %w", err)
		}
		calls := make([]output.LLMToolCall, 0, len(c.ToolCalls))
		for _, call := range c.ToolCalls {
			calls = append(calls, output.LLMToolCall{
				ID:               call.CallID,
				Name:             call.ToolName,
				Arguments:        call.Arguments,
				ThoughtSignature: call.ThoughtSignature,
			})
		}
		return output.LLMMessage{
			Role:             output.LLMRoleAssistant,
			Content:          c.Text,
			ReasoningContent: c.ReasoningContent,
			ToolCalls:        calls,
		}, nil
	case chat.RoleToolResult:
		var c chat.ToolResultContent
		if err := json.Unmarshal(row.Content, &c); err != nil {
			return output.LLMMessage{}, fmt.Errorf("decode tool result chat content: %w", err)
		}
		return output.LLMMessage{
			Role:    output.LLMMessageRole("tool:" + c.CallID),
			Content: c.Output,
		}, nil
	default:
		return output.LLMMessage{}, fmt.Errorf("%w: unknown chat message role %q", chat.ErrInvalid, row.Role)
	}
}
