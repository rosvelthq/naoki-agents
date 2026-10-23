package deepseek

import (
	"encoding/json"
	"errors"
	"fmt"

	"naokiagents/service/core/ports/output"
)

// ToolResultRole encodes a tool-result message without widening the port.
func ToolResultRole(callID string) output.LLMMessageRole {
	return output.LLMMessageRole("tool:" + callID)
}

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
			ContentParts:     toContentParts(m.ContentParts),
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

func fromCompleteResponse(resp chatResponse, model string) (output.LLMCompleteResult, error) {
	if len(resp.Choices) == 0 {
		return output.LLMCompleteResult{}, fmt.Errorf("deepseek: empty choices")
	}
	first := resp.Choices[0]
	return output.LLMCompleteResult{
		Content: first.Message.Content,
		Usage:   tokenUsage(model, resp.Usage),
	}, nil
}

func fromSendResponse(resp chatResponse, model string) (output.LLMSendResponse, error) {
	if len(resp.Choices) == 0 {
		return output.LLMSendResponse{}, errors.New("deepseek: empty choices")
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
	return output.LLMSendResponse{
		Content:          c.Message.Content,
		ReasoningContent: c.Message.ReasoningContent,
		ToolCalls:        calls,
		FinishReason:     fromAPIFinishReason(c.FinishReason, len(calls) > 0),
		Usage:            tokenUsage(model, resp.Usage),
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

func tokenUsage(model string, u chatUsage) output.LLMTokenUsage {
	hit := u.PromptCacheHitTokens
	miss := u.PromptCacheMissTokens
	if u.PromptTokensDetails != nil {
		hit = u.PromptTokensDetails.CachedTokens
		miss = u.PromptTokens - hit
		if miss < 0 {
			miss = 0
		}
	}
	if miss == 0 && hit == 0 {
		miss = u.PromptTokens
	} else if miss == 0 {
		miss = u.PromptTokens - hit
		if miss < 0 {
			miss = 0
		}
	}
	return output.LLMTokenUsage{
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

func toContentParts(parts []output.LLMContentPart) []contentPart {
	var out []contentPart
	for _, p := range parts {
		if p.Type == "image" {
			url := p.ImageURL
			if url == "" && p.ImageB64 != "" {
				url = "data:" + p.MediaType + ";base64," + p.ImageB64
			}
			if url != "" {
				out = append(out, contentPart{Type: "image_url", ImageURL: &imageURL{URL: url}})
			}
		} else if p.Text != "" {
			out = append(out, contentPart{Type: "text", Text: p.Text})
		}
	}
	return out
}
