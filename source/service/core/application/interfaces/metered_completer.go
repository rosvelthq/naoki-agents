package interfaces

import (
	"context"

	"naokiagents/platform/llm"
	"naokiagents/service/core/domain/llmusage"
)

// MeteredCompleter runs and bills one LLM completion as a single-turn agent run.
type MeteredCompleter interface {
	Complete(context.Context, llm.Client, llmusage.Attribution, []llm.Message, llm.CompleteOptions) (llm.CompleteResult, error)
}
