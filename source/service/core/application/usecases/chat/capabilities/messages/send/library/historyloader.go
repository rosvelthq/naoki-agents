package library

import (
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/chat"
	"naokiagents/service/core/ports/output"
)

func MessagesToLLM(rows []chat.Message) ([]output.LLMMessage, error) {
	out := make([]output.LLMMessage, 0, len(rows))
	for _, row := range rows {
		msg, err := MessageToLLM(row)
		if err != nil {
			return nil, err
		}
		out = append(out, msg)
	}
	return out, nil
}

func MessageToLLM(row chat.Message) (output.LLMMessage, error) {
	switch row.Role {
	case chat.RoleUser:
		var c chat.UserContent
		if err := json.Unmarshal(row.Content, &c); err != nil {
			return output.LLMMessage{}, fmt.Errorf("decode user chat content: %w", err)
		}
		return output.LLMMessage{Role: output.LLMRoleUser, Content: c.Text}, nil
	case chat.RoleAssistant:
		var c chat.AssistantContent
		if err := json.Unmarshal(row.Content, &c); err != nil {
			return output.LLMMessage{}, fmt.Errorf("decode assistant chat content: %w", err)
		}
		calls := make([]output.LLMToolCall, 0, len(c.ToolCalls))
		for _, call := range c.ToolCalls {
			calls = append(calls, output.LLMToolCall{
				ID:        call.CallID,
				Name:      call.ToolName,
				Arguments: call.Arguments,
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
			Content: truncateToolResult(c.Output),
		}, nil
	default:
		return output.LLMMessage{}, fmt.Errorf("%w: unknown chat message role %q", chat.ErrInvalid, row.Role)
	}
}

func truncateToolResult(s string) string {
	const max = 8 * 1024
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	firstLine := strings.SplitN(s, "\n", 2)[0]
	return firstLine + "\n(truncated)"
}

// EstimateTokens returns a rough token estimate for a message (4 chars per token).
// It is intentionally coarse — used for load-shedding only, not billing.
func EstimateTokens(msg output.LLMMessage) int {
	n := (len(msg.Content) + len(msg.ReasoningContent)) / 4
	for _, call := range msg.ToolCalls {
		n += len(call.Arguments) / 4
	}
	if n < 1 {
		return 1
	}
	return n
}

// TruncateByTokens drops the oldest messages from history until the estimated
// total token count fits within maxTokens. It always keeps at least one message.
// Returns history unchanged when maxTokens <= 0.
func TruncateByTokens(history []output.LLMMessage, maxTokens int) []output.LLMMessage {
	if maxTokens <= 0 || len(history) == 0 {
		return history
	}
	total := 0
	for i := len(history) - 1; i >= 0; i-- {
		total += EstimateTokens(history[i])
		if total > maxTokens && i < len(history)-1 {
			return history[i+1:]
		}
	}
	return history
}
