package anthropic

// Prices per 1M tokens (USD). Source: https://www.anthropic.com/pricing (2025-05).
const (
	claudeOpus4InputPer1M    = 15.00
	claudeOpus4OutputPer1M   = 75.00
	claudeSonnet4InputPer1M  = 3.00
	claudeSonnet4OutputPer1M = 15.00
	claudeHaiku4InputPer1M   = 0.80
	claudeHaiku4OutputPer1M  = 4.00
)

type modelPricing struct {
	inputPer1M  float64
	outputPer1M float64
}

var pricingTable = map[string]modelPricing{
	"claude-opus-4-6":           {claudeOpus4InputPer1M, claudeOpus4OutputPer1M},
	"claude-sonnet-4-6":         {claudeSonnet4InputPer1M, claudeSonnet4OutputPer1M},
	"claude-haiku-4-5-20251001": {claudeHaiku4InputPer1M, claudeHaiku4OutputPer1M},
	"claude-haiku-4-5":          {claudeHaiku4InputPer1M, claudeHaiku4OutputPer1M},
}

func computeCost(model string, prompt, completion int) float64 {
	p, ok := pricingTable[model]
	if !ok {
		return 0
	}
	return float64(prompt)/1_000_000*p.inputPer1M + float64(completion)/1_000_000*p.outputPer1M
}

const (
	cacheReadMultiplier  = 0.10
	cacheWriteMultiplier = 1.25
)

func cacheCost(model string, cacheRead, cacheWrite int) float64 {
	p, ok := pricingTable[model]
	if !ok {
		return 0
	}
	return float64(cacheRead)/1_000_000*p.inputPer1M*cacheReadMultiplier +
		float64(cacheWrite)/1_000_000*p.inputPer1M*cacheWriteMultiplier
}

// Context window and max output per model. Source: https://docs.anthropic.com/en/docs/about-claude/models (2025-05).
// 95% margin applied following deepseek convention.
var modelLimitsTable = map[string]struct {
	contextWindow int
	maxOutput     int
}{
	"claude-opus-4-6": {
		contextWindow: 200_000 * 95 / 100,
		maxOutput:     32_000 * 95 / 100,
	},
	"claude-sonnet-4-6": {
		contextWindow: 200_000 * 95 / 100,
		maxOutput:     64_000 * 95 / 100,
	},
	"claude-haiku-4-5-20251001": {
		contextWindow: 200_000 * 95 / 100,
		maxOutput:     8_192 * 95 / 100,
	},
	"claude-haiku-4-5": {
		contextWindow: 200_000 * 95 / 100,
		maxOutput:     8_192 * 95 / 100,
	},
}
