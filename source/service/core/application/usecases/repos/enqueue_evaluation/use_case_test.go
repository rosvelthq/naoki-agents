package enqueue_evaluation

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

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
	if existing, ok := f.byKey[j.IdempotencyKey]; ok {
		return existing, nil
	}
	j.ID = "job-" + j.IdempotencyKey
	f.enqueues = append(f.enqueues, j)
	if f.byKey == nil {
		f.byKey = map[string]job.Job{}
	}
	f.byKey[j.IdempotencyKey] = j
	return j, nil
}
func (*fakeQueue) Claim(context.Context, string, []job.Kind) (job.Job, error) {
	panic("unused")
}
func (*fakeQueue) Complete(context.Context, string, job.Status, string) error { panic("unused") }
func (*fakeQueue) Fail(context.Context, string, string) error                { panic("unused") }
func (*fakeQueue) Cancel(context.Context, string) error                      { panic("unused") }
func (*fakeQueue) ListByTicketID(context.Context, string) ([]job.Job, error) { return nil, nil }
func (*fakeQueue) GetByID(context.Context, string) (*job.Job, error)          { panic("unused") }
func (*fakeQueue) Redrive(context.Context, string, bool, bool) error          { panic("unused") }
func (*fakeQueue) ListRedriveable(context.Context, int) ([]string, error)     { panic("unused") }

func TestExecute_HappyPath(t *testing.T) {
	fq := &fakeQueue{}
	uc := NewUseCase(fq)
	resp, err := uc.Execute(context.Background(), Command{RepositoryID: "repo-1"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if resp.JobID == "" {
		t.Fatalf("expected JobID, got empty")
	}
	if len(fq.enqueues) != 1 {
		t.Fatalf("enqueues = %d", len(fq.enqueues))
	}
	got := fq.enqueues[0]
	if got.Kind != job.KindNaokifileEvaluation {
		t.Errorf("kind = %s, want %s", got.Kind, job.KindNaokifileEvaluation)
	}
	if got.IdempotencyKey != "repo:repo-1:naokifile-evaluation" {
		t.Errorf("idem key = %q", got.IdempotencyKey)
	}
	if got.LockKey != "repo:repo-1" {
		t.Errorf("lock key = %q", got.LockKey)
	}
	var p Payload
	if err := json.Unmarshal(got.Payload, &p); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if p.RepositoryID != "repo-1" {
		t.Errorf("payload repo id = %q", p.RepositoryID)
	}
}

func TestExecute_IdempotencySuffix(t *testing.T) {
	fq := &fakeQueue{}
	uc := NewUseCase(fq)
	if _, err := uc.Execute(context.Background(), Command{RepositoryID: "repo-1", IdempotencySuffix: "abc123"}); err != nil {
		t.Fatal(err)
	}
	if got := fq.enqueues[0].IdempotencyKey; got != "repo:repo-1:naokifile-evaluation:abc123" {
		t.Errorf("idem key = %q", got)
	}
}

func TestExecute_DuplicateIdempotencyReusesRow(t *testing.T) {
	fq := &fakeQueue{}
	uc := NewUseCase(fq)
	if _, err := uc.Execute(context.Background(), Command{RepositoryID: "repo-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.Execute(context.Background(), Command{RepositoryID: "repo-1"}); err != nil {
		t.Fatal(err)
	}
	if len(fq.enqueues) != 1 {
		t.Errorf("duplicate enqueue: %d", len(fq.enqueues))
	}
}

func TestExecute_EmptyRepositoryID(t *testing.T) {
	fq := &fakeQueue{}
	uc := NewUseCase(fq)
	if _, err := uc.Execute(context.Background(), Command{}); err == nil {
		t.Fatal("expected error on empty repository_id")
	}
	if len(fq.enqueues) != 0 {
		t.Errorf("unexpected enqueue on empty id")
	}
}

func TestExecute_QueueErrorPropagates(t *testing.T) {
	uc := NewUseCase(errQueue{})
	if _, err := uc.Execute(context.Background(), Command{RepositoryID: "repo-1"}); err == nil {
		t.Fatal("expected error from queue")
	}
}

type errQueue struct{}

func (errQueue) Enqueue(context.Context, job.Job) (job.Job, error) {
	return job.Job{}, errors.New("boom")
}
func (errQueue) Claim(context.Context, string, []job.Kind) (job.Job, error) { panic("unused") }
func (errQueue) Complete(context.Context, string, job.Status, string) error { panic("unused") }
func (errQueue) Fail(context.Context, string, string) error                { panic("unused") }
func (errQueue) Cancel(context.Context, string) error                      { panic("unused") }
func (errQueue) ListByTicketID(context.Context, string) ([]job.Job, error) { return nil, nil }
func (errQueue) GetByID(context.Context, string) (*job.Job, error)          { panic("unused") }
func (errQueue) Redrive(context.Context, string, bool, bool) error          { panic("unused") }
func (errQueue) ListRedriveable(context.Context, int) ([]string, error)     { panic("unused") }
