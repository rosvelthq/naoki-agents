package gemini

// Prices per 1M tokens (USD). Source: https://ai.google.dev/pricing (2025-05).
// Note: gemini-2.5-pro has tiered pricing (≤200K prompt tokens uses lower rate);
// the base rate is used here for simplicity.
const (
	gemini20FlashInputPer1M  = 0.10
	gemini20FlashOutputPer1M = 0.40
	gemini25ProInputPer1M    = 1.25
	gemini25ProOutputPer1M   = 10.00
	gemini25FlashInputPer1M  = 0.15
	gemini25FlashOutputPer1M = 0.60
)

type modelPricing struct {
	inputPer1M  float64
	outputPer1M float64
}

var pricingTable = map[string]modelPricing{
	"gemini-2.0-flash":   {gemini20FlashInputPer1M, gemini20FlashOutputPer1M},
	"gemini-2.5-pro":     {gemini25ProInputPer1M, gemini25ProOutputPer1M},
	"gemini-2.5-flash":   {gemini25FlashInputPer1M, gemini25FlashOutputPer1M},
}

func computeCost(model string, prompt, completion int) float64 {
	p, ok := pricingTable[model]
	if !ok {
		return 0
	}
	return float64(prompt)/1_000_000*p.inputPer1M + float64(completion)/1_000_000*p.outputPer1M
}

// Context window and max output per model. Source: https://ai.google.dev/gemini-api/docs/models (2025-05).
// 95% margin applied following deepseek convention.
var modelLimitsTable = map[string]struct {
	contextWindow int
	maxOutput     int
}{
	"gemini-2.0-flash": {
		contextWindow: 1_000_000 * 95 / 100,
		maxOutput:     8_192 * 95 / 100,
	},
	"gemini-2.5-pro": {
		contextWindow: 1_000_000 * 95 / 100,
		maxOutput:     65_536 * 95 / 100,
	},
	"gemini-2.5-flash": {
		contextWindow: 1_000_000 * 95 / 100,
		maxOutput:     65_536 * 95 / 100,
	},
}
