package deepseek

// Per-million-token prices (USD) per https://api-docs.deepseek.com/quick_start/pricing.
// v4-pro is currently in a 75%-off promo through 2026-05-31; the values
// here are the *promo* prices so cost-tracking matches the bill. Update
// once the promo ends.
//
// deepseek-chat / deepseek-reasoner are legacy aliases that DeepSeek has
// announced will be deprecated; they currently route to v4-flash
// (non-thinking) and v4-flash thinking mode respectively. Kept in the
// table so any in-flight requests still produce a non-zero cost.
const (
	deepseekV4FlashInputPer1M  = 0.14 // cache-miss
	deepseekV4FlashOutputPer1M = 0.28
	deepseekV4ProInputPer1M    = 0.435 // promo (was 1.74)
	deepseekV4ProOutputPer1M   = 0.87  // promo (was 3.48)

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
	"deepseek-v4-flash": {deepseekV4FlashInputPer1M, deepseekV4FlashOutputPer1M},
	"deepseek-v4-pro":   {deepseekV4ProInputPer1M, deepseekV4ProOutputPer1M},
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
