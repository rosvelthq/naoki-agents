package jobredriver

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
	redrivejob "naokiagents/service/core/application/usecases/jobs/redrive"
)

// fakeQueue records ListRedriveable calls and delegates Redrive.
type fakeQueue struct {
	ids      []string
	redriven []string
	getJob   *job.Job
}

func (f *fakeQueue) ListRedriveable(_ context.Context, _ int) ([]string, error) {
	return f.ids, nil
}
func (f *fakeQueue) Redrive(_ context.Context, id string, _ bool, _ bool) error {
	f.redriven = append(f.redriven, id)
	return nil
}
func (f *fakeQueue) GetByID(_ context.Context, _ string) (*job.Job, error) { return f.getJob, nil }

func (*fakeQueue) Enqueue(context.Context, job.Job) (job.Job, error)          { panic("unused") }
func (*fakeQueue) Claim(context.Context, string, []job.Kind) (job.Job, error) { panic("unused") }
func (*fakeQueue) Complete(context.Context, string, job.Status, string) error { panic("unused") }
func (*fakeQueue) Fail(context.Context, string, string) error                 { panic("unused") }
func (*fakeQueue) Cancel(context.Context, string) error                       { panic("unused") }
func (*fakeQueue) ListByTicketID(context.Context, string) ([]job.Job, error)  { panic("unused") }

var _ output.JobQueue = (*fakeQueue)(nil)

func failedJobWith(id string) *job.Job {
	now := time.Now()
	return &job.Job{
		ID:         id,
		Kind:       job.KindEvaluation,
		Status:     job.StatusFailed,
		FinishedAt: &now,
	}
}

func TestRedriver_SweepRedrives(t *testing.T) {
	j := failedJobWith("j-1")
	q := &fakeQueue{ids: []string{"j-1"}, getJob: j}
	uc := redrivejob.NewUseCase(q, nil)
	r := New(q, uc, Config{Tick: time.Hour, Batch: 5}, nil)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately so Run returns after first sweep

	// Run one sweep manually.
	if err := r.sweep(ctx); err != nil {
		t.Fatalf("sweep error: %v", err)
	}
	if len(q.redriven) == 0 {
		t.Fatal("expected at least one redrive call")
	}
	found := false
	for _, id := range q.redriven {
		if id == "j-1" {
			found = true
		}
	}
	if !found {
		t.Fatalf("j-1 not redriven; got %v", q.redriven)
	}
}

func TestRedriver_EmptyQueueNoOp(t *testing.T) {
	q := &fakeQueue{ids: nil}
	uc := redrivejob.NewUseCase(q, nil)
	r := New(q, uc, Config{}, nil)
	if err := r.sweep(context.Background()); err != nil {
		t.Fatalf("unexpected error on empty queue: %v", err)
	}
	if len(q.redriven) != 0 {
		t.Fatalf("expected no redrives, got %d", len(q.redriven))
	}
}

func TestRedriver_RunStopsOnCancel(t *testing.T) {
	q := &fakeQueue{}
	uc := redrivejob.NewUseCase(q, nil)
	r := New(q, uc, Config{Tick: time.Millisecond}, nil)

	var ticks atomic.Int32
	r.tick = func(ctx context.Context, _ time.Duration) bool {
		if ticks.Add(1) >= 3 {
			return false
		}
		return ctx.Err() == nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	r.Run(ctx)
}
