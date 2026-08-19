package output

import (
	"context"
	"errors"

	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmusage"
)

var ErrLLMUsageMessageNotFound = errors.New("llm usage message not found")

// LLMUsageRecalculationRepository appends a computed record while preserving
// raw message usage.
type LLMUsageRecalculationRepository interface {
	GetMessageForPricing(context.Context, string) (llmusage.Message, error)
	AppendMessageCalculation(context.Context, string, appvars.PriceQuote, string) error
}
