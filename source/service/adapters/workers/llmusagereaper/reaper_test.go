package llmusagereaper

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
)

var _ output.LLMUsageRepository = (*stubUsageRepo)(nil)

type stubUsageRepo struct {
	before time.Time
	limit  int
	n      int
}

func (s *stubUsageRepo) StartTurn(context.Context, llmusage.Attribution) (llmusage.Turn, error) {
	return llmusage.Turn{}, nil
}
func (s *stubUsageRepo) FinalizeTurn(context.Context, output.FinalizeTurnInput) (llmusage.Turn, llmusage.PlateTotals, error) {
	return llmusage.Turn{}, llmusage.PlateTotals{}, nil
}
func (s *stubUsageRepo) RecordMessage(context.Context, llmusage.Message) error { return nil }
func (s *stubUsageRepo) ListOpenTurns(context.Context, time.Time, int) ([]llmusage.Turn, error) {
	return nil, nil
}
func (s *stubUsageRepo) RecoverOpenTurns(_ context.Context, startedBefore time.Time, limit int) (int, error) {
	s.before = startedBefore
	s.limit = limit
	return s.n, nil
}
func (s *stubUsageRepo) SumPlate(context.Context, string, string, string, string) (llmusage.PlateTotals, error) {
	return llmusage.PlateTotals{}, nil
}
func (s *stubUsageRepo) SumOrganization(context.Context, string, string, time.Time, time.Time) (llmusage.PeriodTotals, error) {
	return llmusage.PeriodTotals{}, nil
}

func TestSweepOnce_UsesReapAgeCutoff(t *testing.T) {
	now := time.Date(2026, 8, 19, 18, 0, 0, 0, time.UTC)
	stub := &stubUsageRepo{n: 3}
	reaper := NewReaper(stub, Config{ReapAge: 30 * time.Minute, BatchSize: 25}, nil)
	reaper.now = func() time.Time { return now }

	got, err := reaper.SweepOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got != 3 {
		t.Fatalf("recovered=%d", got)
	}
	want := now.Add(-30 * time.Minute)
	if !stub.before.Equal(want) || stub.limit != 25 {
		t.Fatalf("before=%s limit=%d", stub.before, stub.limit)
	}
}
