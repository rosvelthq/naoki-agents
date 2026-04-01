package ports

import (
	"context"

	"naokiagents/core/domain/tool"
)

type LLMClient interface {
	SendMessage(ctx context.Context, messages []LLMMessage, tools []tool.Tool, opts LLMOptions) (LLMResponse, error)

	// ModelLimits returns the context window size and output token limit for
	// the given model name. If the model is unknown, implementations should
	// return sensible defaults rather than zero values.
	ModelLimits(model string) ModelLimits
}

// ModelLimits describes the token capacity of a model.
type ModelLimits struct {
	ContextWindow int // total input+output token budget
	MaxOutput     int // max tokens the model can generate in one response
}

// Thresholds derives compaction / warning bands from the context window.
func (l ModelLimits) Thresholds() ModelThresholds {
	w := l.ContextWindow
	return ModelThresholds{
		SoftBudget: int64(float64(w) * 0.60), // 60% — start warning
		HardBudget: int64(float64(w) * 0.80), // 80% — trigger compaction
		MaxBudget:  int64(w),                 // 100% — hard limit
	}
}

// ModelThresholds are the derived token-usage bands for a model.
type ModelThresholds struct {
	SoftBudget int64 // warn / nudge the agent
	HardBudget int64 // trigger compaction
	MaxBudget  int64 // hard stop
}
