package agentloop

import (
	"context"

	"naokiagents/platform/llm"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/agentruntime"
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
func (m *MeteredCompleter) Complete(ctx context.Context, client llm.Client, attr llmusage.Attribution, msgs []llm.Message, opts llm.CompleteOptions) (llm.CompleteResult, error) {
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
	result llm.CompleteResult
	opts   llm.CompleteOptions
}

func (l *singleTurnLoop) Run(ctx context.Context, in agentruntime.Input) (agentruntime.Result, error) {
	var err error
	l.result, err = in.LLMClient.Complete(ctx, []llm.Message(in.Conversation), l.opts)

	if in.Events != nil && in.Events.OnTurn != nil {
		in.Events.OnTurn(ctx, agentruntime.TurnEvent{
			Iteration: 1,
			Response: &llm.SendResponse{
				Content:      l.result.Content,
				Usage:        l.result.Usage,
				FinishReason: llm.FinishStop,
			},
			Err: err,
		})
	}

	model := l.result.Usage.Model
	if model == "" {
		model = in.Options.Model
	}
	result := agentruntime.Result{
		IterationCount: 1,
		TokensUsed:     l.result.Usage.TotalTokens,
		FinalMessage:   l.result.Content,
		Model:          model,
		StopReason:     agentruntime.StopDone,
	}
	if err != nil {
		result.StopReason = agentruntime.StopProviderError
	}
	if in.Events != nil && in.Events.OnFinished != nil {
		in.Events.OnFinished(ctx, result)
	}
	return result, err
}
