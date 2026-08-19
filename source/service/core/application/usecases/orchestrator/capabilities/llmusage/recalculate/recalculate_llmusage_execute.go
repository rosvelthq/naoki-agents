package recalculate

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmusage"
	domainuuid "naokiagents/service/core/domain/uuid"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	messageID := strings.TrimSpace(cmd.MessageID)
	reason := strings.TrimSpace(cmd.Reason)
	if !domainuuid.IsValid(messageID) || cmd.PricedAt.IsZero() ||
		(reason != llmusage.CalculationReasonCorrection && reason != llmusage.CalculationReasonManual) {
		return Response{}, fmt.Errorf("%w: message_id, priced_at, and a correction/manual reason are required", ErrInvalidCommand)
	}

	message, err := u.repository.GetMessageForPricing(ctx, messageID)
	if err != nil {
		return Response{}, err
	}
	quote, pricingErr := u.pricing.QuoteLLMUsage(appvars.PriceInput{
		Model:               message.Model,
		At:                  cmd.PricedAt.UTC(),
		PromptTokens:        message.PromptTokens,
		CompletionTokens:    message.CompletionTokens,
		CacheReadTokens:     message.CacheReadTokens,
		CacheCreationTokens: message.CacheCreationTokens,
	})
	if errors.Is(pricingErr, appvars.ErrCatalogMiss) {
		return Response{}, fmt.Errorf("%w for model %q", ErrCatalogMiss, message.Model)
	}
	if errors.Is(pricingErr, appvars.ErrCatalogAmbiguous) {
		return Response{}, fmt.Errorf("%w for model %q", ErrCatalogAmbiguous, message.Model)
	}
	if pricingErr != nil {
		return Response{}, fmt.Errorf("quote llm usage: %w", pricingErr)
	}
	if err := u.repository.AppendMessageCalculation(ctx, messageID, quote, reason); err != nil {
		return Response{}, err
	}
	return Response{}, nil
}
