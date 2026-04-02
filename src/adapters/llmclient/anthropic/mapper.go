package anthropic

import (
	"encoding/json"
	"fmt"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
)

// toAPIMessages converts port-level messages into the Anthropic format.
// System messages are extracted and returned separately, since the
// Anthropic API takes system as a top-level field.
func toAPIMessages(messages []ports.LLMMessage) (system string, out []apiMessage) {
	for i := 0; i < len(messages); i++ {
		m := messages[i]
		switch m.Role {
		case ports.RoleSystem:
			if system == "" {
				system = m.Content
			} else {
				system += "\n\n" + m.Content
			}

		case ports.RoleUser:
			out = append(out, apiMessage{
				Role:    "user",
				Content: []contentBlock{{Type: "text", Text: m.Content}},
			})

		case ports.RoleAssistant:
			var blocks []contentBlock
			if m.Content != "" {
				blocks = append(blocks, contentBlock{Type: "text", Text: m.Content})
			}
			for _, tc := range m.ToolCalls {
				blocks = append(blocks, contentBlock{
					Type:  "tool_use",
					ID:    tc.ID,
					Name:  tc.Name,
					Input: tc.Arguments,
				})
			}
			if len(blocks) == 0 {
				blocks = []contentBlock{{Type: "text", Text: ""}}
			}
			out = append(out, apiMessage{Role: "assistant", Content: blocks})

		case ports.RoleTool:
			// Collect consecutive tool-result messages into a single user message,
			// as required by the Anthropic API.
			var results []contentBlock
			for i < len(messages) && messages[i].Role == ports.RoleTool {
				results = append(results, contentBlock{
					Type:          "tool_result",
					ToolUseID:     messages[i].ToolCallID,
					ResultContent: messages[i].Content,
				})
				if i+1 < len(messages) && messages[i+1].Role == ports.RoleTool {
					i++
				} else {
					break
				}
			}
			out = append(out, apiMessage{Role: "user", Content: results})
		}
	}
	return system, out
}

func toAPITools(tools []tool.Tool) []apiTool {
	out := make([]apiTool, len(tools))
	for i, t := range tools {
		params := t.Parameters.Raw()
		if params == nil {
			params = json.RawMessage("{}")
		}
		out[i] = apiTool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: params,
		}
	}
	return out
}

func fromAPIResponse(resp messagesResponse) (ports.LLMResponse, error) {
	if len(resp.Content) == 0 {
		return ports.LLMResponse{}, fmt.Errorf("anthropic: response has no content blocks")
	}

	var content string
	var toolCalls []ports.LLMToolCall

	for _, block := range resp.Content {
		switch block.Type {
		case "text":
			if content != "" {
				content += "\n"
			}
			content += block.Text
		case "tool_use":
			toolCalls = append(toolCalls, ports.LLMToolCall{
				ID:        block.ID,
				Name:      block.Name,
				Arguments: block.Input,
			})
		}
	}

	total := resp.Usage.InputTokens + resp.Usage.OutputTokens
	return ports.LLMResponse{
		Content:   content,
		ToolCalls: toolCalls,
		Usage: ports.TokenUsage{
			PromptTokens:     resp.Usage.InputTokens,
			CompletionTokens: resp.Usage.OutputTokens,
			TotalTokens:      total,
		},
		FinishReason: mapStopReason(resp.StopReason),
	}, nil
}

func mapStopReason(reason string) ports.FinishReason {
	switch reason {
	case "end_turn":
		return ports.FinishStop
	case "tool_use":
		return ports.FinishToolCalls
	case "max_tokens":
		return ports.FinishLength
	default:
		return ports.FinishError
	}
}
