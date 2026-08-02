package done

import (
	"context"

	agentlooptools "naokiagents/service/core/application/library/tools"
)

// Gate vetoes completion. It reports a reason the agent can act on rather than
// an error: a blocked done is feedback inside the loop, not a failed run.
type Gate func(ctx context.Context) (allowed bool, reason string)

type Tool struct {
	gate Gate
}

func New() *Tool { return &Tool{} }

// WithGate attaches a completion precondition. Without one, done always exits.
func (t *Tool) WithGate(gate Gate) *Tool {
	t.gate = gate
	return t
}

var _ agentlooptools.Tool = (*Tool)(nil)
