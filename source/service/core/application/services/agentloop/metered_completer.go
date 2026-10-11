package agentloop

import (
	"context"

	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
)

// MeteredCompleter bills single-turn completions like loop turns.
type MeteredCompleter struct {
	repo    output.LLMUsageRepository
	pricing output.LLMPricingCatalog
	logger  output.Logger
}

func NewMeteredCompleter(repo output.LLMUsageRepository, pricing output.LLMPricingCatalog, logger output.Logger) *MeteredCompleter {
	return &MeteredCompleter{repo: repo, pricing: pricing, logger: logger}
}

// Complete runs one provider completion through TrackUsage while preserving the
// completion result and error expected by single-turn callers.
func (m *MeteredCompleter) Complete(ctx context.Context, client output.LLMClient, attr llmusage.Attribution, msgs []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	inner := &singleTurnLoop{opts: opts}
	loop := TrackUsage(inner, m.repo, m.pricing, m.logger)
	_, err := loop.Run(ctx, RunInput{
		Conversation: Conversation(msgs),
		LLMClient:    client,
		Options:      RunOptions{Model: opts.Model},
		Usage:        attr,
	})
	return inner.result, err
}

type singleTurnLoop struct {
	result output.LLMCompleteResult
	opts   output.LLMCompleteOptions
}

func (l *singleTurnLoop) Run(ctx context.Context, in RunInput) (RunResult, error) {
	var err error
	l.result, err = in.LLMClient.Complete(ctx, in.Conversation, l.opts)

	if in.Events != nil && in.Events.OnTurn != nil {
		in.Events.OnTurn(ctx, TurnEvent{
			Iteration: 1,
			Response: &output.LLMSendResponse{
				Content:      l.result.Content,
				Usage:        l.result.Usage,
				FinishReason: output.FinishStop,
			},
			Err: err,
		})
	}

	model := l.result.Usage.Model
	if model == "" {
		model = in.Options.Model
	}
	result := RunResult{
		IterationCount: 1,
		TokensUsed:     l.result.Usage.TotalTokens,
		FinalMessage:   l.result.Content,
		Model:          model,
		StopReason:     StopDone,
	}
	if err != nil {
		result.StopReason = StopProviderError
	}
	if in.Events != nil && in.Events.OnFinished != nil {
		in.Events.OnFinished(ctx, result)
	}
	return result, err
}
