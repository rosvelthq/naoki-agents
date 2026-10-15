package library

import (
	"context"

	"naokiagents/service/core/application/library/referencehints"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// WithReferenceHints resolves a preview selection carried by the turn's newest
// user message (see referencehints.ForTurn) and logs every resolution.
func WithReferenceHints(ctx context.Context, newHost func() referencehints.Host, logger output.Logger, system string, history []output.LLMMessage) string {
	latest := ""
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == output.LLMRoleUser {
			latest = history[i].Content
			break
		}
	}
	var logResolution func(referencehints.Stats)
	if logger != nil {
		logResolution = func(stats referencehints.Stats) {
			logger.Log(domainlog.NewInfo("reference hints resolved", domainlog.Fields(
				"refs", stats.Refs,
				"candidates", stats.Candidates,
				"ms", stats.Duration.Milliseconds(),
				"timed_out", stats.TimedOut,
			)))
		}
	}
	return referencehints.ForTurn(ctx, newHost, logResolution, system, latest)
}
