package jobdispatch_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	currentorganization "naokiagents/service/core/application/services/currentorganization"
	evalenqueue "naokiagents/service/core/application/library/jobenqueue/ticketsevaluation"
	execenqueue "naokiagents/service/core/application/library/jobenqueue/ticketsexecution"
	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/application/services/jobdispatch"
	"naokiagents/service/core/domain/job"
)

type fakeQueue struct {
	mu       sync.Mutex
	enqueues []job.Job
}

func (f *fakeQueue) Enqueue(_ context.Context, j job.Job) (job.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	j.ID = "job-" + j.Idempotency
	f.enqueues = append(f.enqueues, j)
	return j, nil
}
func (*fakeQueue) Claim(context.Context, string, []job.Kind) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (*fakeQueue) Complete(context.Context, string, job.LogStatus, string, json.RawMessage) error {
	panic("unused")
}
func (*fakeQueue) Fail(context.Context, string, string, time.Time) error     { panic("unused") }
func (*fakeQueue) Cancel(context.Context, string) error                      { panic("unused") }
func (*fakeQueue) ListByTicketID(context.Context, string) ([]job.Job, error) { return nil, nil }
func (*fakeQueue) ListActiveByProjectID(context.Context, string) ([]job.Job, error) {
	return nil, nil
}
func (*fakeQueue) GetByID(context.Context, string) (*job.Job, error) { panic("unused") }
func (*fakeQueue) GetByIDs(context.Context, []string) (map[string]*job.Job, error) {
	return map[string]*job.Job{}, nil
}
func (*fakeQueue) Snooze(context.Context, string, string, time.Time) error   { panic("unused") }
func (*fakeQueue) TouchActivityBatch(context.Context, []string) error          { return nil }

func TestEnqueue_Execution(t *testing.T) {
	fq := &fakeQueue{}
	svc := jobdispatch.New(fq)
	ref := "eval-1"
	ctx := currentorganization.WithContextOrganizationID(context.Background(), "org-1")
	stored, err := svc.Enqueue(ctx, execenqueue.JobRequest{TicketID: "t-1", EvaluationRef: &ref})
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 1 {
		t.Fatalf("stored = %d", len(stored))
	}
	got := fq.enqueues[0]
	if got.Kind != job.KindExecution || got.Idempotency != "org:org-1:ticket:t-1:tickets_execution" {
		t.Fatalf("job = %+v", got)
	}
	if got.OrganizationID != "org-1" {
		t.Fatalf("OrganizationID = %q, want org-1", got.OrganizationID)
	}
}

func TestEnqueue_RequiresOrganizationID(t *testing.T) {
	svc := jobdispatch.New(&fakeQueue{})
	if _, err := svc.Enqueue(context.Background(), execenqueue.JobRequest{TicketID: "t-1"}); err == nil {
		t.Fatal("expected error without organization_id")
	}
}

func TestEnqueue_ExplicitOrganizationID(t *testing.T) {
	fq := &fakeQueue{}
	svc := jobdispatch.New(fq)
	if _, err := svc.Enqueue(context.Background(), evalenqueue.JobRequest{
		JobConfiguration: jobenqueue.JobConfiguration{OrgID: "org-explicit"},
		Tickets:          []string{"t-1"},
		ProjectID:        "p-1",
	}); err != nil {
		t.Fatal(err)
	}
	if fq.enqueues[0].OrganizationID != "org-explicit" {
		t.Fatalf("OrganizationID = %q", fq.enqueues[0].OrganizationID)
	}
}

func TestEnqueue_EvaluationLockKey(t *testing.T) {
	fq := &fakeQueue{}
	svc := jobdispatch.New(fq)
	before := time.Now()
	ctx := currentorganization.WithContextOrganizationID(context.Background(), "org-1")
	if _, err := svc.Enqueue(ctx, evalenqueue.JobRequest{
		Tickets:   []string{"child-1"},
		ProjectID: "proj-1",
	}); err != nil {
		t.Fatal(err)
	}
	if fq.enqueues[0].LockKey != "org:org-1:project:proj-1" {
		t.Fatalf("lock = %q", fq.enqueues[0].LockKey)
	}
	if fq.enqueues[0].ClaimableAt.Before(before.Add(29 * time.Second)) {
		t.Fatalf("claimable_at = %v, want >=30s defer", fq.enqueues[0].ClaimableAt)
	}
}

func TestEnqueue_NilQueue(t *testing.T) {
	svc := jobdispatch.New(nil)
	if _, err := svc.Enqueue(context.Background(), execenqueue.JobRequest{TicketID: "t-1"}); err == nil {
		t.Fatal("expected error")
	}
}

func TestEnqueue_QueueError(t *testing.T) {
	svc := jobdispatch.New(errQueue{})
	if _, err := svc.Enqueue(context.Background(), execenqueue.JobRequest{TicketID: "t-1"}); err == nil {
		t.Fatal("expected error")
	}
}

func TestEnqueue_PartialBatchOnSecondFailure(t *testing.T) {
	fq := &failAfterFirstQueue{}
	svc := jobdispatch.New(fq)
	ctx := currentorganization.WithContextOrganizationID(context.Background(), "org-1")
	stored, err := svc.Enqueue(ctx,
		execenqueue.JobRequest{TicketID: "t-1"},
		execenqueue.JobRequest{TicketID: "t-2"},
	)
	if err == nil {
		t.Fatal("expected error on second enqueue")
	}
	if stored != nil {
		t.Fatalf("stored on error = %#v, want nil", stored)
	}
	fq.mu.Lock()
	defer fq.mu.Unlock()
	if len(fq.enqueues) != 1 {
		t.Fatalf("persisted jobs = %d, want 1", len(fq.enqueues))
	}
	got := fq.enqueues[0]
	if got.Kind != job.KindExecution || got.Idempotency != "org:org-1:ticket:t-1:tickets_execution" {
		t.Fatalf("first job = %+v", got)
	}
}

type failAfterFirstQueue struct {
	fakeQueue
}

func (f *failAfterFirstQueue) Enqueue(ctx context.Context, j job.Job) (job.Job, error) {
	f.mu.Lock()
	n := len(f.enqueues)
	f.mu.Unlock()
	if n >= 1 {
		return job.Job{}, errors.New("boom")
	}
	return f.fakeQueue.Enqueue(ctx, j)
}

type errQueue struct{}

func (errQueue) Enqueue(context.Context, job.Job) (job.Job, error) {
	return job.Job{}, errors.New("boom")
}
func (errQueue) Claim(context.Context, string, []job.Kind) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (errQueue) Complete(context.Context, string, job.LogStatus, string, json.RawMessage) error {
	panic("unused")
}
func (errQueue) Fail(context.Context, string, string, time.Time) error     { panic("unused") }
func (errQueue) Cancel(context.Context, string) error                      { panic("unused") }
func (errQueue) ListByTicketID(context.Context, string) ([]job.Job, error) { return nil, nil }
func (errQueue) ListActiveByProjectID(context.Context, string) ([]job.Job, error) {
	return nil, nil
}
func (errQueue) GetByID(context.Context, string) (*job.Job, error) { panic("unused") }
func (errQueue) GetByIDs(context.Context, []string) (map[string]*job.Job, error) {
	return map[string]*job.Job{}, nil
}
func (errQueue) Snooze(context.Context, string, string, time.Time) error   { panic("unused") }
func (errQueue) TouchActivityBatch(context.Context, []string) error          { return nil }
