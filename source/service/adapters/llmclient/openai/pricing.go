package openai

// Prices per 1M tokens (USD). Source: https://openai.com/api/pricing/ (2025-05).
const (
	gpt4oInputPer1M      = 2.50
	gpt4oOutputPer1M     = 10.00
	gpt4oMiniInputPer1M  = 0.15
	gpt4oMiniOutputPer1M = 0.60
	o1InputPer1M         = 15.00
	o1OutputPer1M        = 60.00
	o3MiniInputPer1M     = 1.10
	o3MiniOutputPer1M    = 4.40
)

type modelPricing struct {
	inputPer1M  float64
	outputPer1M float64
}

var pricingTable = map[string]modelPricing{
	"gpt-4o":             {gpt4oInputPer1M, gpt4oOutputPer1M},
	"gpt-4o-2024-11-20":  {gpt4oInputPer1M, gpt4oOutputPer1M},
	"gpt-4o-mini":        {gpt4oMiniInputPer1M, gpt4oMiniOutputPer1M},
	"o1":                 {o1InputPer1M, o1OutputPer1M},
	"o3-mini":            {o3MiniInputPer1M, o3MiniOutputPer1M},
}

func computeCost(model string, prompt, completion int) float64 {
	p, ok := pricingTable[model]
	if !ok {
		return 0
	}
	return float64(prompt)/1_000_000*p.inputPer1M + float64(completion)/1_000_000*p.outputPer1M
}

// Context window and max output per model. Source: https://platform.openai.com/docs/models (2025-05).
// 95% margin applied following deepseek convention.
var modelLimitsTable = map[string]struct {
	contextWindow int
	maxOutput     int
}{
	"gpt-4o": {
		contextWindow: 128_000 * 95 / 100,
		maxOutput:     16_384 * 95 / 100,
	},
	"gpt-4o-2024-11-20": {
		contextWindow: 128_000 * 95 / 100,
		maxOutput:     16_384 * 95 / 100,
	},
	"gpt-4o-mini": {
		contextWindow: 128_000 * 95 / 100,
		maxOutput:     16_384 * 95 / 100,
	},
	"o1": {
		contextWindow: 200_000 * 95 / 100,
		maxOutput:     100_000 * 95 / 100,
	},
	"o3-mini": {
		contextWindow: 200_000 * 95 / 100,
		maxOutput:     100_000 * 95 / 100,
	},
}
