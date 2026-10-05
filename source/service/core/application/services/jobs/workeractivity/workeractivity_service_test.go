package workeractivity

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	workeractivitylib "naokiagents/service/core/application/library/workeractivity"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

type recordingQueue struct {
	batches [][]string
}

func (r *recordingQueue) Enqueue(context.Context, job.Job) (job.Job, error) { panic("unused") }
func (r *recordingQueue) Claim(context.Context, string, []job.Kind) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (r *recordingQueue) ClaimCapped(context.Context, string, job.Kind, job.Caps) (job.Job, job.JobLog, error) {
	return job.Job{}, job.JobLog{}, output.ErrNoJob
}
func (r *recordingQueue) Complete(context.Context, job.Lease, job.LogStatus, string, json.RawMessage) error {
	panic("unused")
}
func (r *recordingQueue) Fail(context.Context, job.Lease, string, time.Time) error { panic("unused") }
func (r *recordingQueue) Snooze(context.Context, job.Lease, string, time.Time) error {
	panic("unused")
}
func (r *recordingQueue) Cancel(context.Context, string) error { panic("unused") }
func (r *recordingQueue) ListByKeys(context.Context, []string, bool) ([]job.Job, error) {
	panic("unused")
}
func (r *recordingQueue) GetByID(context.Context, string) (*job.Job, error) { panic("unused") }
func (r *recordingQueue) GetByIDs(context.Context, []string) (map[string]*job.Job, error) {
	panic("unused")
}
func (r *recordingQueue) TouchActivityBatch(_ context.Context, jobIDs []string) error {
	if len(jobIDs) == 0 {
		return nil
	}
	cp := make([]string, len(jobIDs))
	copy(cp, jobIDs)
	r.batches = append(r.batches, cp)
	return nil
}

var _ output.JobQueue = (*recordingQueue)(nil)

func newTestService(t *testing.T, q output.JobQueue) *service {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return NewService(ctx, q, nil).(*service)
}

func TestTouch_DedupesPending(t *testing.T) {
	s := newTestService(t, &recordingQueue{})
	s.Touch(context.Background(), "job-1")
	s.Touch(context.Background(), "job-1")
	s.Touch(context.Background(), "job-2")
	if got := s.pendingCount(); got != 2 {
		t.Fatalf("pendingCount() = %d, want 2", got)
	}
}

func TestFlushNow_EmptiesPendingAndCallsBatch(t *testing.T) {
	rec := &recordingQueue{}
	s := newTestService(t, rec)
	s.Touch(context.Background(), "job-a")
	s.Touch(context.Background(), "job-b")
	s.flushNow(context.Background())

	if s.pendingCount() != 0 {
		t.Fatalf("pending not cleared, count=%d", s.pendingCount())
	}
	if len(rec.batches) != 1 {
		t.Fatalf("expected 1 batch, got %d", len(rec.batches))
	}
	if len(rec.batches[0]) != 2 {
		t.Fatalf("expected 2 ids in batch, got %v", rec.batches[0])
	}
}

func TestFlushNow_NoOpWhenEmpty(t *testing.T) {
	rec := &recordingQueue{}
	s := newTestService(t, rec)
	s.flushNow(context.Background())
	if len(rec.batches) != 0 {
		t.Fatalf("expected no batches, got %d", len(rec.batches))
	}
}

type failingQueue struct {
	calls int
}

func (f *failingQueue) Enqueue(context.Context, job.Job) (job.Job, error) { panic("unused") }
func (f *failingQueue) Claim(context.Context, string, []job.Kind) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (f *failingQueue) ClaimCapped(context.Context, string, job.Kind, job.Caps) (job.Job, job.JobLog, error) {
	return job.Job{}, job.JobLog{}, output.ErrNoJob
}
func (f *failingQueue) Complete(context.Context, job.Lease, job.LogStatus, string, json.RawMessage) error {
	panic("unused")
}
func (f *failingQueue) Fail(context.Context, job.Lease, string, time.Time) error { panic("unused") }
func (f *failingQueue) Snooze(context.Context, job.Lease, string, time.Time) error {
	panic("unused")
}
func (f *failingQueue) Cancel(context.Context, string) error { panic("unused") }
func (f *failingQueue) ListByKeys(context.Context, []string, bool) ([]job.Job, error) {
	panic("unused")
}
func (f *failingQueue) GetByID(context.Context, string) (*job.Job, error) { panic("unused") }
func (f *failingQueue) GetByIDs(context.Context, []string) (map[string]*job.Job, error) {
	panic("unused")
}
func (f *failingQueue) TouchActivityBatch(context.Context, []string) error {
	f.calls++
	return errors.New("db down")
}

func TestFlushNow_RequeuesOnFailure(t *testing.T) {
	batch := &failingQueue{}
	s := newTestService(t, batch)
	s.Touch(context.Background(), "job-retry")
	s.flushNow(context.Background())

	if batch.calls != 1 {
		t.Fatalf("expected 1 batch call, got %d", batch.calls)
	}
	if s.pendingCount() != 1 {
		t.Fatalf("expected job requeued, pending=%d", s.pendingCount())
	}
}

func TestNewService_NilQueueIsNoop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	s := NewService(ctx, nil, nil)
	if s != workeractivitylib.Noop {
		t.Fatal("expected library noop for nil queue")
	}
	s.Touch(context.Background(), "job-1")
}
