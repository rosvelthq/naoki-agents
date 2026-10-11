package deepseek

import (
	"encoding/json"
	"errors"
	"fmt"

	"naokiagents/platform/llm"
)

// ToolResultRole encodes a tool-result message without widening the port.
func ToolResultRole(callID string) llm.Role {
	return llm.Role("tool:" + callID)
}

func toAPIMessages(msgs []llm.Message) []chatMessage {
	out := make([]chatMessage, 0, len(msgs))
	for _, m := range msgs {
		role := string(m.Role)
		if id, ok := toolResultID(role); ok {
			out = append(out, chatMessage{
				Role:       "tool",
				ToolCallID: id,
				Content:    m.Content,
			})
			continue
		}
		out = append(out, chatMessage{
			Role:             toAPIRole(m.Role),
			Content:          m.Content,
			ReasoningContent: m.ReasoningContent,
			ToolCalls:        toAPIToolCalls(m.ToolCalls),
		})
	}
	return out
}

func toolResultID(role string) (string, bool) {
	const prefix = "tool:"
	if len(role) <= len(prefix) || role[:len(prefix)] != prefix {
		return "", false
	}
	return role[len(prefix):], true
}

func toAPIToolCalls(calls []llm.ToolCall) []chatToolCall {
	if len(calls) == 0 {
		return nil
	}
	out := make([]chatToolCall, len(calls))
	for i, c := range calls {
		out[i] = chatToolCall{
			ID:   c.ID,
			Type: "function",
			Function: chatToolCallObject{
				Name:      c.Name,
				Arguments: string(c.Arguments),
			},
		}
	}
	return out
}

func toAPIRole(r llm.Role) string {
	switch r {
	case llm.RoleSystem:
		return "system"
	case llm.RoleUser:
		return "user"
	case llm.RoleAssistant:
		return "assistant"
	default:
		return string(r)
	}
}

func toAPITools(tools []llm.ToolSchema) []chatTool {
	if len(tools) == 0 {
		return nil
	}
	out := make([]chatTool, len(tools))
	for i, t := range tools {
		params := t.Schema
		if len(params) == 0 {
			params = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		out[i] = chatTool{
			Type: "function",
			Function: chatToolFunc{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  params,
			},
		}
	}
	return out
}

func fromCompleteResponse(resp chatResponse, model string) (llm.CompleteResult, error) {
	if len(resp.Choices) == 0 {
		return llm.CompleteResult{}, fmt.Errorf("deepseek: empty choices")
	}
	first := resp.Choices[0]
	return llm.CompleteResult{
		Content: first.Message.Content,
		Usage:   tokenUsage(model, resp.Usage),
	}, nil
}

func fromSendResponse(resp chatResponse, model string) (llm.SendResponse, error) {
	if len(resp.Choices) == 0 {
		return llm.SendResponse{}, errors.New("deepseek: empty choices")
	}
	c := resp.Choices[0]
	calls := make([]llm.ToolCall, 0, len(c.Message.ToolCalls))
	for _, tc := range c.Message.ToolCalls {
		args := json.RawMessage(tc.Function.Arguments)
		if len(args) == 0 {
			args = json.RawMessage(`{}`)
		}
		calls = append(calls, llm.ToolCall{
			ID:        tc.ID,
			Name:      tc.Function.Name,
			Arguments: args,
		})
	}
	return llm.SendResponse{
		Content:          c.Message.Content,
		ReasoningContent: c.Message.ReasoningContent,
		ToolCalls:        calls,
		FinishReason:     fromAPIFinishReason(c.FinishReason, len(calls) > 0),
		Usage:            tokenUsage(model, resp.Usage),
	}, nil
}

func fromAPIFinishReason(s string, hasToolCalls bool) llm.FinishReason {
	switch s {
	case "stop":
		if hasToolCalls {
			return llm.FinishToolUse
		}
		return llm.FinishStop
	case "tool_calls", "function_call":
		return llm.FinishToolUse
	case "length":
		return llm.FinishLength
	case "content_filter", "refusal":
		return llm.FinishRefusal
	default:
		if hasToolCalls {
			return llm.FinishToolUse
		}
		return llm.FinishStop
	}
}

func tokenUsage(model string, u chatUsage) llm.TokenUsage {
	hit := u.PromptCacheHitTokens
	miss := u.PromptCacheMissTokens
	if miss == 0 && hit == 0 {
		miss = u.PromptTokens
	} else if miss == 0 {
		miss = u.PromptTokens - hit
		if miss < 0 {
			miss = 0
		}
	}
	return llm.TokenUsage{
		Model: model,
		// The output port defines PromptTokens as non-cached billable input;
		// TotalTokens retains the provider's full token count.
		PromptTokens:     miss,
		CompletionTokens: u.CompletionTokens,
		TotalTokens:      u.TotalTokens,
		CacheReadTokens:  hit,
	}
}

func errf(sentinel error, format string, args ...any) error {
	return fmt.Errorf(format+": %w", append(args, sentinel)...)
}
