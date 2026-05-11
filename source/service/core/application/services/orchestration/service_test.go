package orchestration_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"naokiagents/service/core/application/services/orchestration"
	"naokiagents/service/core/domain/job"
)

type fakeQueue struct {
	mu       sync.Mutex
	enqueues []job.Job
	byKey    map[string]job.Job
}

func (f *fakeQueue) Enqueue(_ context.Context, j job.Job) (job.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if existing, ok := f.byKey[j.Idempotency]; ok {
		return existing, nil
	}
	j.ID = "job-" + j.Idempotency
	f.enqueues = append(f.enqueues, j)
	if f.byKey == nil {
		f.byKey = map[string]job.Job{}
	}
	f.byKey[j.Idempotency] = j
	return j, nil
}
func (*fakeQueue) Claim(context.Context, string, []job.Kind) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (*fakeQueue) Complete(context.Context, string, job.LogStatus, string, json.RawMessage) error { panic("unused") }
func (*fakeQueue) Fail(context.Context, string, string, time.Time) error                          { panic("unused") }
func (*fakeQueue) Cancel(context.Context, string) error                                            { panic("unused") }
func (*fakeQueue) ListByTicketID(context.Context, string) ([]job.Job, error)                       { return nil, nil }
func (*fakeQueue) GetByID(context.Context, string) (*job.Job, error)                               { panic("unused") }
func (*fakeQueue) Snooze(context.Context, string, string, time.Time) error                         { panic("unused") }

func TestEnqueueEvaluation_HappyPath(t *testing.T) {
	fq := &fakeQueue{}
	svc := orchestration.NewService(fq)
	jobID, err := svc.EnqueueEvaluation(context.Background(), "repo-1", "")
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if jobID == "" {
		t.Fatalf("expected JobID, got empty")
	}
	if len(fq.enqueues) != 1 {
		t.Fatalf("enqueues = %d", len(fq.enqueues))
	}
	got := fq.enqueues[0]
	if got.Kind != job.KindNaokifileEvaluation {
		t.Errorf("kind = %s, want %s", got.Kind, job.KindNaokifileEvaluation)
	}
	if got.Idempotency != "repo:repo-1:naokifile-evaluation" {
		t.Errorf("idem key = %q", got.Idempotency)
	}
	if got.LockKey != "repo:repo-1" {
		t.Errorf("lock key = %q", got.LockKey)
	}
	var p orchestration.Payload
	if err := json.Unmarshal(got.Payload, &p); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if p.RepositoryID != "repo-1" {
		t.Errorf("payload repo id = %q", p.RepositoryID)
	}
}

func TestEnqueueEvaluation_IdempotencySuffix(t *testing.T) {
	fq := &fakeQueue{}
	svc := orchestration.NewService(fq)
	if _, err := svc.EnqueueEvaluation(context.Background(), "repo-1", "abc123"); err != nil {
		t.Fatal(err)
	}
	if got := fq.enqueues[0].Idempotency; got != "repo:repo-1:naokifile-evaluation:abc123" {
		t.Errorf("idem key = %q", got)
	}
}

func TestEnqueueEvaluation_DuplicateIdempotencyReusesRow(t *testing.T) {
	fq := &fakeQueue{}
	svc := orchestration.NewService(fq)
	if _, err := svc.EnqueueEvaluation(context.Background(), "repo-1", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.EnqueueEvaluation(context.Background(), "repo-1", ""); err != nil {
		t.Fatal(err)
	}
	if len(fq.enqueues) != 1 {
		t.Errorf("duplicate enqueue: %d", len(fq.enqueues))
	}
}

func TestEnqueueEvaluation_EmptyRepositoryID(t *testing.T) {
	fq := &fakeQueue{}
	svc := orchestration.NewService(fq)
	if _, err := svc.EnqueueEvaluation(context.Background(), "", ""); err == nil {
		t.Fatal("expected error on empty repository_id")
	}
	if len(fq.enqueues) != 0 {
		t.Errorf("unexpected enqueue on empty id")
	}
}

func TestEnqueueEvaluation_QueueErrorPropagates(t *testing.T) {
	svc := orchestration.NewService(errQueue{})
	if _, err := svc.EnqueueEvaluation(context.Background(), "repo-1", ""); err == nil {
		t.Fatal("expected error from queue")
	}
}

type errQueue struct{}

func (errQueue) Enqueue(context.Context, job.Job) (job.Job, error) {
	return job.Job{}, errors.New("boom")
}
func (errQueue) Claim(context.Context, string, []job.Kind) (job.Job, job.JobLog, error) { panic("unused") }
func (errQueue) Complete(context.Context, string, job.LogStatus, string, json.RawMessage) error { panic("unused") }
func (errQueue) Fail(context.Context, string, string, time.Time) error                          { panic("unused") }
func (errQueue) Cancel(context.Context, string) error                                            { panic("unused") }
func (errQueue) ListByTicketID(context.Context, string) ([]job.Job, error)                       { return nil, nil }
func (errQueue) GetByID(context.Context, string) (*job.Job, error)                               { panic("unused") }
func (errQueue) Snooze(context.Context, string, string, time.Time) error                         { panic("unused") }
