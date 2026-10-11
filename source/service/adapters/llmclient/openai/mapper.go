package openai

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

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
				Content:    mustJSONString(m.Content),
			})
			continue
		}
		out = append(out, chatMessage{
			Role:      toAPIRole(m.Role),
			Content:   encodeContent(m),
			ToolCalls: toAPIToolCalls(m.ToolCalls),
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

func encodeContent(m output.LLMMessage) json.RawMessage {
	if len(m.ContentParts) == 0 {
		return mustJSONString(m.Content)
	}
	type imageURL struct {
		URL string `json:"url"`
	}
	type part struct {
		Type     string    `json:"type"`
		Text     string    `json:"text,omitempty"`
		ImageURL *imageURL `json:"image_url,omitempty"`
	}
	parts := make([]part, 0, len(m.ContentParts))
	for _, p := range m.ContentParts {
		switch p.Type {
		case "image":
			url := p.ImageURL
			if url == "" && p.ImageB64 != "" {
				url = "data:" + p.MediaType + ";base64," + p.ImageB64
			}
			if url != "" {
				parts = append(parts, part{Type: "image_url", ImageURL: &imageURL{URL: url}})
			}
		default:
			if strings.TrimSpace(p.Text) != "" {
				parts = append(parts, part{Type: "text", Text: p.Text})
			}
		}
	}
	if len(parts) == 0 {
		return mustJSONString(m.Content)
	}
	if len(parts) == 1 && parts[0].Type == "text" {
		return mustJSONString(parts[0].Text)
	}
	b, err := json.Marshal(parts)
	if err != nil {
		return mustJSONString(m.Content)
	}
	return b
}

func mustJSONString(s string) json.RawMessage {
	b, _ := json.Marshal(s)
	return b
}

func contentString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	type part struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	var parts []part
	if err := json.Unmarshal(raw, &parts); err == nil {
		var b strings.Builder
		for _, p := range parts {
			if p.Type == "text" && p.Text != "" {
				b.WriteString(p.Text)
			}
		}
		return b.String()
	}
	return string(raw)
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
		return output.LLMCompleteResult{}, fmt.Errorf("openai: empty choices")
	}
	first := resp.Choices[0]
	return output.LLMCompleteResult{
		Content: contentString(first.Message.Content),
		Usage:   tokenUsage(model, resp.Usage),
	}, nil
}

func fromSendResponse(resp chatResponse, model string) (output.LLMSendResponse, error) {
	if len(resp.Choices) == 0 {
		return output.LLMSendResponse{}, errors.New("openai: empty choices")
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
		Content:      contentString(c.Message.Content),
		ToolCalls:    calls,
		FinishReason: fromAPIFinishReason(c.FinishReason, len(calls) > 0),
		Usage:        tokenUsage(model, resp.Usage),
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
	case "content_filter":
		return output.FinishRefusal
	default:
		if hasToolCalls {
			return output.FinishToolUse
		}
		return output.FinishStop
	}
}

func errf(sentinel error, format string, args ...any) error {
	return fmt.Errorf(format+": %w", append(args, sentinel)...)
}

// tokenUsage maps OpenAI usage onto the port, whose PromptTokens is the
// non-cached input only: OpenAI's prompt_tokens includes the cached part and
// reports it again under prompt_tokens_details.cached_tokens.
func tokenUsage(model string, u chatUsage) output.LLMTokenUsage {
	cached := u.PromptTokensDetails.CachedTokens
	prompt := u.PromptTokens - cached
	if prompt < 0 {
		prompt = 0
	}
	return output.LLMTokenUsage{
		Model:            model,
		PromptTokens:     prompt,
		CompletionTokens: u.CompletionTokens,
		TotalTokens:      u.TotalTokens,
		CacheReadTokens:  cached,
	}
}
