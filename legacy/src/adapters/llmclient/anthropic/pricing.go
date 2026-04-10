package anthropic

import "naokiagents/core/ports"

// Per-million-token prices (USD) as of 2025-05.
// https://docs.anthropic.com/en/docs/about-claude/models
type modelPricing struct {
	inputPer1M  float64
	outputPer1M float64
}

var pricingTable = map[string]modelPricing{
	"claude-opus-4-20250514":    {15.00, 75.00},
	"claude-sonnet-4-20250514":  {3.00, 15.00},
	"claude-haiku-3-5-20241022": {0.80, 4.00},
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
