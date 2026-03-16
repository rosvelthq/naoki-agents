package deepseek

import (
	"encoding/json"
	"fmt"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
)

func toAPIMessages(messages []ports.LLMMessage, model string) []chatMessage {
	isReasoner := model == "deepseek-reasoner"
	out := make([]chatMessage, len(messages))
	for i, m := range messages {
		msg := chatMessage{
			Role:       string(m.Role),
			Content:    m.Content,
			ToolCallID: m.ToolCallID,
		}
		// deepseek-reasoner requires reasoning_content on ALL assistant messages.
		// Include it when present, or as empty string when the model demands it
		// (e.g. after context summarization creates assistant messages without it).
		if m.Role == ports.RoleAssistant {
			if m.ReasoningContent != "" {
				rc := m.ReasoningContent
				msg.ReasoningContent = &rc
			} else if isReasoner {
				empty := ""
				msg.ReasoningContent = &empty
			}
		}
		if len(m.ToolCalls) > 0 {
			msg.ToolCalls = make([]chatToolCall, len(m.ToolCalls))
			for j, tc := range m.ToolCalls {
				msg.ToolCalls[j] = chatToolCall{
					ID:   tc.ID,
					Type: "function",
					Function: chatFunction{
						Name:      tc.Name,
						Arguments: string(tc.Arguments),
					},
				}
			}
		}
		out[i] = msg
	}
	return out
}

func toAPITools(tools []tool.Tool) []chatTool {
	out := make([]chatTool, len(tools))
	for i, t := range tools {
		params := t.Parameters.Raw()
		if params == nil {
			params = json.RawMessage("{}")
		}
		out[i] = chatTool{
			Type: "function",
			Function: chatToolFunction{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  params,
			},
		}
	}
	return out
}

func fromAPIResponse(resp chatResponse) (ports.LLMResponse, error) {
	if len(resp.Choices) == 0 {
		return ports.LLMResponse{}, fmt.Errorf("deepseek: response has no choices")
	}

	choice := resp.Choices[0]
	result := ports.LLMResponse{
		Content:   choice.Message.Content,
		ToolCalls: fromAPIToolCalls(choice.Message.ToolCalls),
		Usage: ports.TokenUsage{
			PromptTokens:     resp.Usage.PromptTokens,
			CompletionTokens: resp.Usage.CompletionTokens,
			TotalTokens:      resp.Usage.TotalTokens,
		},
		FinishReason: mapFinishReason(choice.FinishReason),
	}
	if choice.Message.ReasoningContent != nil {
		result.ReasoningContent = *choice.Message.ReasoningContent
	}

	return result, nil
}

func fromAPIToolCalls(calls []chatToolCall) []ports.LLMToolCall {
	if len(calls) == 0 {
		return nil
	}
	out := make([]ports.LLMToolCall, len(calls))
	for i, c := range calls {
		out[i] = ports.LLMToolCall{
			ID:        c.ID,
			Name:      c.Function.Name,
			Arguments: json.RawMessage(c.Function.Arguments),
		}
	}
	return out
}

func mapFinishReason(reason string) ports.FinishReason {
	switch reason {
	case "stop":
		return ports.FinishStop
	case "tool_calls":
		return ports.FinishToolCalls
	case "length":
		return ports.FinishLength
	default:
		return ports.FinishError
	}
}
