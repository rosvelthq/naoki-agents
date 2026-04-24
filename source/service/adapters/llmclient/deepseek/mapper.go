package deepseek

import (
	"fmt"

	"naokiagents/service/core/ports/output"
)

// toAPIMessages converts the port's [output.LLMMessage] slice into the
// wire shape. Empty content is allowed (the DeepSeek API permits
// empty-message turns).
func toAPIMessages(msgs []output.LLMMessage) []chatMessage {
	out := make([]chatMessage, len(msgs))
	for i, m := range msgs {
		out[i] = chatMessage{
			Role:    toAPIRole(m.Role),
			Content: m.Content,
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

// fromAPIResponse picks the first choice and shapes the port response.
// Empty Choices is an API-level violation — surface it as an error so
// the worker classifies it as a tool-class failure.
func fromAPIResponse(resp chatResponse, model string) (output.LLMCompleteResult, error) {
	if len(resp.Choices) == 0 {
		return output.LLMCompleteResult{}, fmt.Errorf("deepseek: empty choices")
	}
	first := resp.Choices[0]
	return output.LLMCompleteResult{
		Content: first.Message.Content,
		Usage: output.LLMTokenUsage{
			PromptTokens:     resp.Usage.PromptTokens,
			CompletionTokens: resp.Usage.CompletionTokens,
			TotalTokens:      resp.Usage.TotalTokens,
			CostUSD:          computeCost(model, resp.Usage.PromptTokens, resp.Usage.CompletionTokens),
		},
	}, nil
}
