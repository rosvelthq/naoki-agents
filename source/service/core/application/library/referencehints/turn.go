package referencehints

import (
	"context"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// ForTurn appends the selected-element section for the turn whose latest user
// message carries ⟦ctx⟧ tokens. newHost is only called when there is a token to
// resolve, so ordinary turns cost nothing; a nil host or any failure leaves the
// system prompt untouched.
func ForTurn(ctx context.Context, newHost func() Host, logger output.Logger, system string, history []output.LLMMessage) string {
	latest := ""
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == output.LLMRoleUser {
			latest = history[i].Content
			break
		}
	}
	refs := Parse(latest)
	if len(refs) == 0 || newHost == nil {
		return system
	}
	host := newHost()
	if host == nil {
		return system
	}
	resolved, stats, err := (Resolver{}).Resolve(ctx, host, refs)
	if logger != nil {
		logger.Log(domainlog.NewInfo("reference hints resolved", domainlog.Fields(
			"refs", stats.Refs,
			"candidates", stats.Candidates,
			"ms", stats.Duration.Milliseconds(),
			"timed_out", stats.TimedOut,
		)))
	}
	if err != nil {
		return system
	}
	section := Prompt(resolved)
	if section == "" {
		return system
	}
	return system + "\n\n" + section
}
