package deepseek

import (
	"encoding/json"
	"errors"
	"fmt"

	"naokiagents/service/core/ports/output"
)

// toAPIMessages converts the port message slice to wire shape. The
// LLMAgent port currently uses the same [output.LLMMessage] as
// LLMClient — system/user/assistant text turns. Tool result turns are
// expressed in the conversation by setting Role to a sentinel
// "tool:<call_id>" and putting the tool result in Content; the loop is
// the only producer, so we keep the port shape narrow and decode the
// sentinel here.
func toAPIMessages(msgs []output.LLMMessage) []chatMessage {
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

// ToolResultRole encodes a tool-result message in an [output.LLMMessage]
// without widening the port. The loop sets Role to
// ToolResultRole(callID) when feeding a tool's output back to the
// model; the adapter rewrites it to the wire-level {role: "tool",
// tool_call_id: ...} shape.
func ToolResultRole(callID string) output.LLMMessageRole {
	return output.LLMMessageRole("tool:" + callID)
}

func toolResultID(role string) (string, bool) {
	const prefix = "tool:"
	if len(role) <= len(prefix) || role[:len(prefix)] != prefix {
		return "", false
	}
	return role[len(prefix):], true
}

// toAPIToolCalls forwards the assistant turn's prior tool_calls so the
// provider sees the round-trip pair (assistant.tool_calls + tool
// messages). Arguments is a JSON-encoded string per the OpenAI spec;
// the port carries it as raw JSON so we cast it to string here.
func toAPIToolCalls(calls []output.LLMToolCall) []chatToolCall {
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

func toAPIRole(r output.LLMMessageRole) string {
	switch r {
	case output.LLMRoleSystem:
		return "system"
	case output.LLMRoleUser:
		return "user"
	case output.LLMRoleAssistant:
		return "assistant"
	default:
		return string(r)
	}
}

func toAPITools(tools []output.ToolSchema) []chatTool {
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

func fromAPIResponse(resp chatResponse, model string) (output.LLMAgentResponse, error) {
	if len(resp.Choices) == 0 {
		return output.LLMAgentResponse{}, errors.New("deepseek: empty choices")
	}
	c := resp.Choices[0]
	calls := make([]output.LLMToolCall, 0, len(c.Message.ToolCalls))
	for _, tc := range c.Message.ToolCalls {
		args := json.RawMessage(tc.Function.Arguments)
		if len(args) == 0 {
			args = json.RawMessage(`{}`)
		}
		calls = append(calls, output.LLMToolCall{
			ID:        tc.ID,
			Name:      tc.Function.Name,
			Arguments: args,
		})
	}
	return output.LLMAgentResponse{
		Content:          c.Message.Content,
		ReasoningContent: c.Message.ReasoningContent,
		ToolCalls:        calls,
		FinishReason:     fromAPIFinishReason(c.FinishReason, len(calls) > 0),
		Usage: output.LLMTokenUsage{
			PromptTokens:     resp.Usage.PromptTokens,
			CompletionTokens: resp.Usage.CompletionTokens,
			TotalTokens:      resp.Usage.TotalTokens,
			CostUSD:          computeCost(model, resp.Usage.PromptTokens, resp.Usage.CompletionTokens),
		},
	}, nil
}

func fromAPIFinishReason(s string, hasToolCalls bool) output.FinishReason {
	switch s {
	case "stop":
		if hasToolCalls {
			return output.FinishToolUse
		}
		return output.FinishStop
	case "tool_calls", "function_call":
		return output.FinishToolUse
	case "length":
		return output.FinishLength
	case "content_filter", "refusal":
		return output.FinishRefusal
	default:
		if hasToolCalls {
			return output.FinishToolUse
		}
		return output.FinishStop
	}
}

// errf wraps a sentinel error with context.
func errf(sentinel error, format string, args ...any) error {
	return fmt.Errorf(format+": %w", append(args, sentinel)...)
}
