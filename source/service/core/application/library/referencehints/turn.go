package referencehints

import "context"

// ForTurn appends the selected-element section when latest (the turn's newest
// user message) carries ⟦ctx⟧ tokens. newHost is only called when there is a
// token to resolve, so ordinary turns cost nothing; a nil host or any failure
// leaves the system prompt untouched. logResolution, when set, receives the
// stats of every resolution attempt.
func ForTurn(ctx context.Context, newHost func() Host, logResolution func(Stats), system, latest string) string {
	refs := Parse(latest)
	if len(refs) == 0 || newHost == nil {
		return system
	}
	host := newHost()
	if host == nil {
		return system
	}
	resolved, stats, err := (Resolver{}).Resolve(ctx, host, refs)
	if logResolution != nil {
		logResolution(stats)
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
