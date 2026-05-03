package execution

import (
	"context"
	"sync"
	"testing"
	"time"

	"naokiagents/service/core/domain/ticketexecution"
)

type fakeExecutions struct {
	mu      sync.Mutex
	rows    []ticketexecution.Attempt
	updates []ticketexecution.Attempt
}

func (f *fakeExecutions) ListRunningStartedBefore(_ context.Context, cutoff time.Time) ([]ticketexecution.Attempt, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []ticketexecution.Attempt
	for _, r := range f.rows {
		if r.Status == ticketexecution.StatusRunning && r.StartedAt.Before(cutoff) {
			out = append(out, r)
		}
	}
	return out, nil
}
func (f *fakeExecutions) Update(_ context.Context, a ticketexecution.Attempt) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates = append(f.updates, a)
	for i, r := range f.rows {
		if r.ID == a.ID {
			f.rows[i] = a
		}
	}
	return nil
}
func (*fakeExecutions) Create(context.Context, ticketexecution.Attempt) (string, error) {
	panic("unused")
}
func (*fakeExecutions) GetLatestForTicket(context.Context, string) (*ticketexecution.Attempt, error) {
	panic("unused")
}
func (*fakeExecutions) InsertWorkspaceOutcome(context.Context, ticketexecution.WorkspaceOutcome) (string, error) {
	panic("unused")
}
func (*fakeExecutions) UpdateWorkspaceOutcomePR(context.Context, string, int) error {
	panic("unused")
}
func (*fakeExecutions) ListWorkspaceOutcomes(context.Context, string) ([]ticketexecution.WorkspaceOutcome, error) {
	panic("unused")
}


func TestReaper_FlipsStaleRunningToAborted(t *testing.T) {
	now := time.Date(2026, 4, 30, 12, 0, 0, 0, time.UTC)
	fe := &fakeExecutions{rows: []ticketexecution.Attempt{
		{ID: "att-stale", TicketID: "t-1", JobID: "j-1",
			Status: ticketexecution.StatusRunning, StartedAt: now.Add(-90 * time.Minute)},
		{ID: "att-fresh", TicketID: "t-2", JobID: "j-2",
			Status: ticketexecution.StatusRunning, StartedAt: now.Add(-5 * time.Minute)},
		{ID: "att-done", TicketID: "t-3", JobID: "j-3",
			Status: ticketexecution.StatusSucceeded, StartedAt: now.Add(-90 * time.Minute)},
	}}
	r := NewReaper(fe, ReaperConfig{Timeout: 60 * time.Minute}, nil)
	r.now = func() time.Time { return now }

	if err := r.sweepOnce(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if len(fe.updates) != 1 {
		t.Fatalf("Update calls = %d, want 1; got %+v", len(fe.updates), fe.updates)
	}
	got := fe.updates[0]
	if got.ID != "att-stale" {
		t.Errorf("aborted wrong row: %+v", got)
	}
	if got.Status != ticketexecution.StatusAborted {
		t.Errorf("status = %s, want Aborted", got.Status)
	}
	if got.StoppedReason != ticketexecution.StoppedReasonCancelled {
		t.Errorf("stopped_reason = %s, want Cancelled", got.StoppedReason)
	}
	if got.CompletedAt == nil {
		t.Error("CompletedAt not set")
	}
}

func TestReaper_NoStale_NoOp(t *testing.T) {
	now := time.Date(2026, 4, 30, 12, 0, 0, 0, time.UTC)
	fe := &fakeExecutions{rows: []ticketexecution.Attempt{
		{ID: "fresh", Status: ticketexecution.StatusRunning, StartedAt: now.Add(-time.Minute)},
	}}
	r := NewReaper(fe, ReaperConfig{Timeout: time.Hour}, nil)
	r.now = func() time.Time { return now }
	if err := r.sweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(fe.updates) != 0 {
		t.Errorf("expected no updates, got %d", len(fe.updates))
	}
}

func TestReaper_DefaultsApply(t *testing.T) {
	r := NewReaper(&fakeExecutions{}, ReaperConfig{}, nil)
	if r.cfg.Interval != DefaultReaperInterval {
		t.Errorf("Interval default = %v, want %v", r.cfg.Interval, DefaultReaperInterval)
	}
	if r.cfg.Timeout != DefaultReaperTimeout {
		t.Errorf("Timeout default = %v, want %v", r.cfg.Timeout, DefaultReaperTimeout)
	}
}
