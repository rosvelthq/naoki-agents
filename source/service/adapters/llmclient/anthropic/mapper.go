package anthropic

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

// toAPIMessages separates system messages (returned as top-level system prompt)
// and converts the rest to Anthropic content blocks.
// Consecutive tool_result messages are merged into a single user turn as
// required by the Anthropic Messages API.
func toAPIMessages(msgs []output.LLMMessage) (system string, messages []msg) {
	var sysParts []string
	for _, m := range msgs {
		role := string(m.Role)

		if m.Role == output.LLMRoleSystem {
			sysParts = append(sysParts, m.Content)
			continue
		}

		if id, ok := toolResultID(role); ok {
			block := contentBlock{
				Type:      "tool_result",
				ToolUseID: id,
				Content:   m.Content,
			}
			// Merge consecutive tool_result blocks into one user turn.
			if canMergeToolResult(messages) {
				messages[len(messages)-1].Content = append(messages[len(messages)-1].Content, block)
			} else {
				messages = append(messages, msg{Role: "user", Content: []contentBlock{block}})
			}
			continue
		}

		apiRole := toAPIRole(m.Role)
		var blocks []contentBlock

		if len(m.ContentParts) > 0 {
			for _, p := range m.ContentParts {
				switch p.Type {
				case "image":
					if p.ImageURL != "" {
						blocks = append(blocks, contentBlock{
							Type: "image",
							Source: &imageSource{
								Type: "url",
								URL:  p.ImageURL,
							},
						})
					} else if p.ImageB64 != "" {
						blocks = append(blocks, contentBlock{
							Type: "image",
							Source: &imageSource{
								Type:      "base64",
								MediaType: p.MediaType,
								Data:      p.ImageB64,
							},
						})
					}
				default:
					if strings.TrimSpace(p.Text) != "" {
						blocks = append(blocks, contentBlock{Type: "text", Text: p.Text})
					}
				}
			}
		} else if m.Content != "" {
			blocks = append(blocks, contentBlock{Type: "text", Text: m.Content})
		}

		for _, tc := range m.ToolCalls {
			args := tc.Arguments
			if len(args) == 0 {
				args = json.RawMessage(`{}`)
			}
			blocks = append(blocks, contentBlock{
				Type:  "tool_use",
				ID:    tc.ID,
				Name:  tc.Name,
				Input: args,
			})
		}

		if len(blocks) == 0 {
			blocks = []contentBlock{{Type: "text", Text: ""}}
		}

		messages = append(messages, msg{Role: apiRole, Content: blocks})
	}

	return strings.Join(sysParts, "\n\n"), messages
}

func applyPromptCache(req *messagesRequest, system string, enabled bool) {
	if !enabled {
		if system != "" {
			req.System = system
		}
		return
	}
	if system != "" {
		req.System = []systemBlock{{Type: "text", Text: system, CacheControl: ephemeral()}}
	}
	if n := len(req.Messages); n > 0 {
		blocks := req.Messages[n-1].Content
		if len(blocks) > 0 {
			blocks[len(blocks)-1].CacheControl = ephemeral()
		}
	}
}

// canMergeToolResult reports whether the last message is a user turn composed
// entirely of tool_result blocks (safe to append another tool_result).
func canMergeToolResult(msgs []msg) bool {
	if len(msgs) == 0 {
		return false
	}
	last := msgs[len(msgs)-1]
	if last.Role != "user" {
		return false
	}
	for _, b := range last.Content {
		if b.Type != "tool_result" {
			return false
		}
	}
	return true
}

func toolResultID(role string) (string, bool) {
	const prefix = "tool:"
	if len(role) <= len(prefix) || role[:len(prefix)] != prefix {
		return "", false
	}
	return role[len(prefix):], true
}

func toAPIRole(r output.LLMMessageRole) string {
	switch r {
	case output.LLMRoleUser:
		return "user"
	case output.LLMRoleAssistant:
		return "assistant"
	default:
		return string(r)
	}
}

func toAPITools(tools []output.ToolSchema) []tool {
	if len(tools) == 0 {
		return nil
	}
	out := make([]tool, len(tools))
	for i, t := range tools {
		schema := t.Schema
		if len(schema) == 0 {
			schema = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		out[i] = tool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: schema,
		}
	}
	return out
}

func fromCompleteResponse(resp messagesResponse, model string) (output.LLMCompleteResult, error) {
	var text strings.Builder
	for _, b := range resp.Content {
		if b.Type == "text" {
			text.WriteString(b.Text)
		}
	}
	total := resp.Usage.InputTokens + resp.Usage.OutputTokens
	return output.LLMCompleteResult{
		Content: text.String(),
		Usage: output.LLMTokenUsage{
			Model:               model,
			PromptTokens:        resp.Usage.InputTokens,
			CompletionTokens:    resp.Usage.OutputTokens,
			TotalTokens:         total,
			CacheReadTokens:     resp.Usage.CacheReadInputTokens,
			CacheCreationTokens: resp.Usage.CacheCreationInputTokens,
		},
	}, nil
}

func fromSendResponse(resp messagesResponse, model string) (output.LLMSendResponse, error) {
	if len(resp.Content) == 0 {
		return output.LLMSendResponse{}, errors.New("anthropic: empty content")
	}

	var text strings.Builder
	var reasoning strings.Builder
	var calls []output.LLMToolCall

	for _, b := range resp.Content {
		switch b.Type {
		case "text":
			text.WriteString(b.Text)
		case "thinking":
			reasoning.WriteString(b.Text)
		case "tool_use":
			args := b.Input
			if len(args) == 0 {
				args = json.RawMessage(`{}`)
			}
			calls = append(calls, output.LLMToolCall{
				ID:        b.ID,
				Name:      b.Name,
				Arguments: args,
			})
		}
	}

	total := resp.Usage.InputTokens + resp.Usage.OutputTokens
	return output.LLMSendResponse{
		Content:          text.String(),
		ReasoningContent: reasoning.String(),
		ToolCalls:        calls,
		FinishReason:     fromAPIStopReason(resp.StopReason, len(calls) > 0),
		Usage: output.LLMTokenUsage{
			Model:               model,
			PromptTokens:        resp.Usage.InputTokens,
			CompletionTokens:    resp.Usage.OutputTokens,
			TotalTokens:         total,
			CacheReadTokens:     resp.Usage.CacheReadInputTokens,
			CacheCreationTokens: resp.Usage.CacheCreationInputTokens,
		},
	}, nil
}

func fromAPIStopReason(s string, hasToolCalls bool) output.FinishReason {
	switch s {
	case "tool_use":
		return output.FinishToolUse
	case "max_tokens":
		return output.FinishLength
	case "refusal":
		return output.FinishRefusal
	case "end_turn", "stop_sequence":
		if hasToolCalls {
			return output.FinishToolUse
		}
		return output.FinishStop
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
