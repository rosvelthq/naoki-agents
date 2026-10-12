package agentloop

import "context"

// MonthlyLimitChecker is deliberately local so the loop package does not
// depend on application interfaces (which already use AgentLoop).
type MonthlyLimitChecker interface {
	Check(context.Context, string) error
}

// MonthlyLimit checks completed UTC-month usage before TrackUsage opens a turn.
// It deliberately sits outside TrackUsage so refused runs never StartTurn.
func MonthlyLimit(inner AgentLoop, limits MonthlyLimitChecker) AgentLoop {
	if inner == nil {
		panic("agentloop: MonthlyLimit requires an inner loop")
	}
	if limits == nil {
		return inner
	}
	return &monthlyLimitedLoop{inner: inner, limits: limits}
}

type monthlyLimitedLoop struct {
	inner  AgentLoop
	limits MonthlyLimitChecker
}

func (l *monthlyLimitedLoop) Run(ctx context.Context, in RunInput) (RunResult, error) {
	if err := l.limits.Check(ctx, in.Usage.OrganizationID); err != nil {
		return RunResult{}, err
	}
	return l.inner.Run(ctx, in)
}
