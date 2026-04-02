package openai

import "naokiagents/core/ports"

// Per-million-token prices (USD) as of 2025-05.
// https://openai.com/api/pricing/
type modelPricing struct {
	inputPer1M  float64
	outputPer1M float64
}

var pricingTable = map[string]modelPricing{
	"gpt-4o":      {2.50, 10.00},
	"gpt-4o-mini": {0.15, 0.60},
	"o3-mini":     {1.10, 4.40},
	"o3":          {10.00, 40.00},
	"o4-mini":     {1.10, 4.40},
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
