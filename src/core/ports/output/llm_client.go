package output

import (
	"context"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
)

type LLMClient interface {
	SendMessage(ctx context.Context, messages []ports.LLMMessage, tools []tool.Tool, opts ports.LLMOptions) (ports.LLMResponse, error)

	// ModelLimits returns the context window size and output token limit for
	// the given model name.
	ModelLimits(model string) ports.ModelLimits
}
