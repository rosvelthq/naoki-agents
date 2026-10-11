package openai

import "naokiagents/service/adapters/llmclient/openaicompat"

func fromCompatResponse(resp openaicompat.ChatResponse) chatResponse {
	out := chatResponse{
		ID:    resp.ID,
		Model: resp.Model,
		Usage: chatUsage{
			PromptTokens:     resp.Usage.PromptTokens,
			CompletionTokens: resp.Usage.CompletionTokens,
			TotalTokens:      resp.Usage.TotalTokens,
		},
	}
	out.Usage.PromptTokensDetails.CachedTokens = resp.Usage.PromptTokensDetails.CachedTokens
	for _, c := range resp.Choices {
		msg := chatMessage{
			Role:    c.Message.Role,
			Content: mustJSONString(c.Message.Content),
		}
		for _, tc := range c.Message.ToolCalls {
			msg.ToolCalls = append(msg.ToolCalls, chatToolCall{
				ID:   tc.ID,
				Type: tc.Type,
				Function: chatToolCallObject{
					Name:      tc.Function.Name,
					Arguments: tc.Function.Arguments,
				},
			})
		}
		out.Choices = append(out.Choices, chatChoice{
			Index:        c.Index,
			Message:      msg,
			FinishReason: c.FinishReason,
		})
	}
	return out
}
