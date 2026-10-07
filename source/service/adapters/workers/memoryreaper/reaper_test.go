package memoryreaper

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/ports/output"
)

var _ output.MemoryMaintenance = (*stubRepo)(nil)

type stubRepo struct {
	cutoff time.Time
	limits []int
	counts []int
	calls  int
}

func (s *stubRepo) ArchiveUnused(_ context.Context, cutoff time.Time, limit int) (int, error) {
	s.cutoff = cutoff
	s.limits = append(s.limits, limit)
	s.calls++
	return s.counts[0], nil
}
func (s *stubRepo) ArchiveHarmful(_ context.Context, limit int) (int, error) {
	s.limits = append(s.limits, limit)
	s.calls++
	return s.counts[1], nil
}
func (s *stubRepo) ArchiveUnlinked(_ context.Context, limit int) (int, error) {
	s.limits = append(s.limits, limit)
	s.calls++
	return s.counts[2], nil
}
func (s *stubRepo) DeleteArchived(_ context.Context, cutoff time.Time, limit int) (int, error) {
	if !cutoff.Equal(s.cutoff) {
		return 0, context.Canceled
	}
	s.limits = append(s.limits, limit)
	s.calls++
	return s.counts[3], nil
}

func TestSweepOnceUsesRetentionAndBatchForEveryRule(t *testing.T) {
	now := time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)
	stub := &stubRepo{counts: []int{1, 2, 3, 4}}
	r := NewReaper(stub, Config{BatchSize: 7}, nil)
	r.now = func() time.Time { return now }
	got, err := r.SweepOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !stub.cutoff.Equal(now.Add(-90*24*time.Hour)) || stub.calls != 4 {
		t.Fatalf("cutoff=%s calls=%d", stub.cutoff, stub.calls)
	}
	for _, limit := range stub.limits {
		if limit != 7 {
			t.Fatalf("limits=%v", stub.limits)
		}
	}
	if got != (Counts{Unused: 1, Harmful: 2, Unlinked: 3, Deleted: 4}) {
		t.Fatalf("counts=%+v", got)
	}
}
