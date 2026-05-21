package deepseek

const (
	deepseekV4FlashInputPer1M  = 0.14
	deepseekV4FlashOutputPer1M = 0.28
	deepseekV4ProInputPer1M    = 0.435
	deepseekV4ProOutputPer1M   = 0.87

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

func computeCost(model string, prompt, completion int) float64 {
	p, ok := pricingTable[model]
	if !ok {
		return 0
	}
	return float64(prompt)/1_000_000*p.inputPer1M + float64(completion)/1_000_000*p.outputPer1M
}

const (
	deepseekV4DocContextWindow = 1_000_000
	deepseekV4DocMaxOutput     = 384_000
)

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
