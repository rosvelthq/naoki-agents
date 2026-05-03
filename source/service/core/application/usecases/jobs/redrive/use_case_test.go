package redrive

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

// fakeQueue is a minimal stub of output.JobQueue for redrive tests.
type fakeQueue struct {
	job      *job.Job
	redriven bool
	failErr  error
}

func (f *fakeQueue) GetByID(_ context.Context, _ string) (*job.Job, error) {
	return f.job, nil
}
func (f *fakeQueue) Redrive(_ context.Context, _ string, _ bool, _ bool) error {
	if f.failErr != nil {
		return f.failErr
	}
	f.redriven = true
	return nil
}

func (*fakeQueue) Enqueue(context.Context, job.Job) (job.Job, error)           { panic("unused") }
func (*fakeQueue) Claim(context.Context, string, []job.Kind) (job.Job, error)  { panic("unused") }
func (*fakeQueue) Complete(context.Context, string, job.Status, string) error  { panic("unused") }
func (*fakeQueue) Fail(context.Context, string, string) error                  { panic("unused") }
func (*fakeQueue) Cancel(context.Context, string) error                        { panic("unused") }
func (*fakeQueue) ListByTicketID(context.Context, string) ([]job.Job, error)   { panic("unused") }
func (*fakeQueue) ListRedriveable(context.Context, int) ([]string, error)      { panic("unused") }

func failedJob() *job.Job {
	now := time.Now()
	return &job.Job{
		ID:         "j-1",
		Kind:       job.KindEvaluation,
		Status:     job.StatusFailed,
		FinishedAt: &now,
	}
}

func TestRedrive_HappyPath(t *testing.T) {
	q := &fakeQueue{job: failedJob()}
	uc := NewUseCase(q, nil)
	if _, err := uc.Execute(context.Background(), Command{JobID: "j-1"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !q.redriven {
		t.Fatal("expected Redrive to be called")
	}
}

func TestRedrive_NonFailedRowRejected(t *testing.T) {
	j := failedJob()
	j.Status = job.StatusQueued
	j.FinishedAt = nil
	q := &fakeQueue{job: j}
	uc := NewUseCase(q, nil)
	_, err := uc.Execute(context.Background(), Command{JobID: "j-1"})
	if !errors.Is(err, ErrNotRedriveable) {
		t.Fatalf("want ErrNotRedriveable, got %v", err)
	}
}

func TestRedrive_UnworkableRejectedWithoutForce(t *testing.T) {
	j := failedJob()
	j.Status = job.StatusUnworkable
	q := &fakeQueue{job: j}
	uc := NewUseCase(q, nil)
	_, err := uc.Execute(context.Background(), Command{JobID: "j-1"})
	if !errors.Is(err, ErrUnworkableNoForce) {
		t.Fatalf("want ErrUnworkableNoForce, got %v", err)
	}
}

func TestRedrive_UnworkableAllowedWithForce(t *testing.T) {
	j := failedJob()
	j.Status = job.StatusUnworkable
	q := &fakeQueue{job: j}
	uc := NewUseCase(q, nil)
	if _, err := uc.Execute(context.Background(), Command{JobID: "j-1", Force: true}); err != nil {
		t.Fatalf("unexpected error with Force=true: %v", err)
	}
	if !q.redriven {
		t.Fatal("expected Redrive to be called")
	}
}

func TestRedrive_MissingJobReturnsError(t *testing.T) {
	q := &fakeQueue{job: nil}
	uc := NewUseCase(q, nil)
	_, err := uc.Execute(context.Background(), Command{JobID: "j-missing"})
	if err == nil {
		t.Fatal("expected error for missing job")
	}
}

func TestRedrive_EmptyJobIDReturnsError(t *testing.T) {
	uc := NewUseCase(&fakeQueue{}, nil)
	_, err := uc.Execute(context.Background(), Command{})
	if err == nil {
		t.Fatal("expected error for empty job_id")
	}
}

func TestRedrive_QueueErrorPropagated(t *testing.T) {
	q := &fakeQueue{job: failedJob(), failErr: errors.New("db down")}
	uc := NewUseCase(q, nil)
	_, err := uc.Execute(context.Background(), Command{JobID: "j-1"})
	if err == nil {
		t.Fatal("expected error from queue.Redrive")
	}
}

// ErrNoJob sentinel from output package used in Redrive interface — import
// guard to ensure fakeQueue satisfies the full interface.
var _ output.JobQueue = (*fakeQueue)(nil)
