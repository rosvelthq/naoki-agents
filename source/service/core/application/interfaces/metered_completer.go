package interfaces

import (
	"context"

	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
)

// MeteredCompleter runs and bills one LLM completion as a single-turn agent run.
type MeteredCompleter interface {
	Complete(context.Context, output.LLMClient, llmusage.Attribution, []output.LLMMessage, output.LLMCompleteOptions) (output.LLMCompleteResult, error)
}
