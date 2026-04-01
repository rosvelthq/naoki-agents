package deepseek

import "naokiagents/core/ports"

// Per-million-token prices (USD) as of 2025-05.
// https://api-docs.deepseek.com/quick_start/pricing
const (
	deepseekChatInputPer1M      = 0.14
	deepseekChatOutputPer1M     = 0.28
	deepseekReasonerInputPer1M  = 0.55
	deepseekReasonerOutputPer1M = 2.19
)

type modelPricing struct {
	inputPer1M  float64
	outputPer1M float64
}

var pricingTable = map[string]modelPricing{
	"deepseek-chat":     {deepseekChatInputPer1M, deepseekChatOutputPer1M},
	"deepseek-reasoner": {deepseekReasonerInputPer1M, deepseekReasonerOutputPer1M},
}

// computeCost populates CostUSD on usage based on the model's pricing.
// Unknown models get zero cost.
func computeCost(model string, usage ports.TokenUsage) float64 {
	p, ok := pricingTable[model]
	if !ok {
		return 0
	}
	input := float64(usage.PromptTokens) / 1_000_000 * p.inputPer1M
	output := float64(usage.CompletionTokens) / 1_000_000 * p.outputPer1M
	return input + output
}
