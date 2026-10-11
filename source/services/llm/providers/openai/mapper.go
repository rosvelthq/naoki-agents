package openai

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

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

func encodeContent(m llm.Message) json.RawMessage {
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
		return llm.CompleteResult{}, fmt.Errorf("openai: empty choices")
	}
	first := resp.Choices[0]
	return llm.CompleteResult{
		Content: contentString(first.Message.Content),
		Usage:   tokenUsage(model, resp.Usage),
	}, nil
}

func fromSendResponse(resp chatResponse, model string) (llm.SendResponse, error) {
	if len(resp.Choices) == 0 {
		return llm.SendResponse{}, errors.New("openai: empty choices")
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
		Content:      contentString(c.Message.Content),
		ToolCalls:    calls,
		FinishReason: fromAPIFinishReason(c.FinishReason, len(calls) > 0),
		Usage:        tokenUsage(model, resp.Usage),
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
	case "content_filter":
		return llm.FinishRefusal
	default:
		if hasToolCalls {
			return llm.FinishToolUse
		}
		return llm.FinishStop
	}
}

func errf(sentinel error, format string, args ...any) error {
	return fmt.Errorf(format+": %w", append(args, sentinel)...)
}

// tokenUsage maps OpenAI usage onto the port, whose PromptTokens is the
// non-cached input only: OpenAI's prompt_tokens includes the cached part and
// reports it again under prompt_tokens_details.cached_tokens.
func tokenUsage(model string, u chatUsage) llm.TokenUsage {
	cached := u.PromptTokensDetails.CachedTokens
	prompt := u.PromptTokens - cached
	if prompt < 0 {
		prompt = 0
	}
	return llm.TokenUsage{
		Model:            model,
		PromptTokens:     prompt,
		CompletionTokens: u.CompletionTokens,
		TotalTokens:      u.TotalTokens,
		CacheReadTokens:  cached,
	}
}
