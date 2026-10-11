package list

import (
	"context"
	"fmt"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	// llm_trace:read is organization-scoped and admin-only; the reader already
	// scopes the trace to that org, so inspecting another account's thread is intended.
	exchanges, err := u.reader.ListExchangesByThread(ctx, cmd.OrganizationID, cmd.ThreadID, cmd.Limit)
	if err != nil {
		return Response{}, fmt.Errorf("list LLM exchanges: %w", err)
	}

	items := make([]ExchangeItem, len(exchanges))
	for i, exchange := range exchanges {
		items[i] = ExchangeItem{
			ThreadID:         exchange.ThreadID,
			TurnID:           exchange.TurnID,
			Iteration:        exchange.Iteration,
			RequestedModel:   exchange.RequestedModel,
			ServedModel:      exchange.ServedModel,
			ReasoningLevel:   exchange.ReasoningLevel,
			SystemPrompt:     exchange.SystemPrompt,
			ToolNames:        exchange.ToolNames,
			MessageCount:     exchange.MessageCount,
			RequestBytes:     exchange.RequestBytes,
			Content:          exchange.Content,
			ReasoningContent: exchange.ReasoningContent,
			FinishReason:     exchange.FinishReason,
			ToolCallNames:    exchange.ToolCallNames,
			PromptTokens:     exchange.PromptTokens,
			CompletionTokens: exchange.CompletionTokens,
			TotalTokens:      exchange.TotalTokens,
			LLMElapsedMS:     exchange.LLMElapsed.Milliseconds(),
			Error:            exchange.Error,
			StartedAt:        exchange.StartedAt,
		}
	}

	return Response{Items: items}, nil
}
