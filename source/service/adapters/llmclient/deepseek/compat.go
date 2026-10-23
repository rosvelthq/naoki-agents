package deepseek

import "naokiagents/service/adapters/llmclient/openaicompat"

func fromCompatResponse(resp openaicompat.ChatResponse) chatResponse {
	out := chatResponse{
		ID:    resp.ID,
		Model: resp.Model,
		Usage: chatUsage{
			PromptTokens:          resp.Usage.PromptTokens,
			CompletionTokens:      resp.Usage.CompletionTokens,
			TotalTokens:           resp.Usage.TotalTokens,
			PromptCacheHitTokens:  resp.Usage.PromptCacheHitTokens,
			PromptCacheMissTokens: resp.Usage.PromptCacheMissTokens,
		},
	}
	if cached := resp.Usage.PromptTokensDetails.CachedTokens; cached != 0 {
		out.Usage.PromptTokensDetails = &struct {
			CachedTokens int `json:"cached_tokens"`
		}{CachedTokens: cached}
	}
	for _, c := range resp.Choices {
		msg := chatMessage{
			Role:             c.Message.Role,
			Content:          c.Message.Content,
			ReasoningContent: c.Message.ReasoningContent,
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
