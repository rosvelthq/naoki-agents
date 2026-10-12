package agentloop

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/domain/llmspendlimit"
)

type monthlyChecker func(context.Context, string) error

func (f monthlyChecker) Check(ctx context.Context, org string) error { return f(ctx, org) }

type countedLoop struct{ called bool }

func (l *countedLoop) Run(context.Context, RunInput) (RunResult, error) {
	l.called = true
	return RunResult{}, nil
}

func TestMonthlyLimit_DeniedRunNeverCallsInner(t *testing.T) {
	inner := &countedLoop{}
	limit := &llmspendlimit.ErrMonthlyLimitReached{Dimension: "tokens"}
	_, err := MonthlyLimit(inner, monthlyChecker(func(context.Context, string) error { return limit })).Run(context.Background(), RunInput{})
	if !errors.Is(err, limit) || inner.called {
		t.Fatalf("err=%v called=%v", err, inner.called)
	}
}
