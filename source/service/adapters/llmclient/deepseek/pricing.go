package deepseek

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

// computeCost returns the USD cost of the call. Unknown models → 0.
func computeCost(model string, prompt, completion int) float64 {
	p, ok := pricingTable[model]
	if !ok {
		return 0
	}
	return float64(prompt)/1_000_000*p.inputPer1M + float64(completion)/1_000_000*p.outputPer1M
}
