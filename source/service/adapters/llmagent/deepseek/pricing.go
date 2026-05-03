package deepseek

// Per-million-token prices (USD), kept in sync with the LLMClient
// adapter. v4-pro is currently in a 75%-off promo through 2026-05-31;
// values here are the *promo* prices so cost-tracking matches the bill.
const (
	deepseekV4FlashInputPer1M  = 0.14
	deepseekV4FlashOutputPer1M = 0.28
	deepseekV4ProInputPer1M    = 0.435 // promo (was 1.74)
	deepseekV4ProOutputPer1M   = 0.87  // promo (was 3.48)
)

type modelPricing struct {
	inputPer1M  float64
	outputPer1M float64
}

var pricingTable = map[string]modelPricing{
	"deepseek-v4-flash": {deepseekV4FlashInputPer1M, deepseekV4FlashOutputPer1M},
	"deepseek-v4-pro":   {deepseekV4ProInputPer1M, deepseekV4ProOutputPer1M},
}

func computeCost(model string, prompt, completion int) float64 {
	p, ok := pricingTable[model]
	if !ok {
		return 0
	}
	return float64(prompt)/1_000_000*p.inputPer1M + float64(completion)/1_000_000*p.outputPer1M
}

// Published caps (both models): CONTEXT LENGTH 1M, MAX OUTPUT 384K
// https://api-docs.deepseek.com/quick_start/pricing
//
// Stored values are 95% of those advertised maximums — a guard band vs.
// what the loop may clamp to.
const (
	deepseekV4DocContextWindow = 1_000_000
	deepseekV4DocMaxOutput     = 384_000
)

// modelLimitsTable maps each known model id to its context-window /
// max-output caps. Unknown models fall through to a zero-value
// ModelLimits — the loop layers a conservative default on top.
var modelLimitsTable = map[string]struct {
	contextWindow int
	maxOutput     int
}{
	"deepseek-v4-flash": {
		contextWindow: deepseekV4DocContextWindow * 95 / 100,
		maxOutput:     deepseekV4DocMaxOutput * 95 / 100,
	},
	"deepseek-v4-pro": {
		contextWindow: deepseekV4DocContextWindow * 95 / 100,
		maxOutput:     deepseekV4DocMaxOutput * 95 / 100,
	},
}
