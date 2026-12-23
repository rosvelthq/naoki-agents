package naokifileevaluation_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"naokiagents/service/core/application/library/jobenqueue"
	naokifileenqueue "naokiagents/service/core/application/library/jobenqueue/naokifileevaluation"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/application/services/jobdispatch"
	"naokiagents/service/core/domain/job"
)

func TestJobRequest_PayloadBytes(t *testing.T) {
	raw, err := naokifileenqueue.JobRequest{RepositoryID: "repo-1"}.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["repository_id"] != "repo-1" {
		t.Fatalf("repository_id = %v", doc["repository_id"])
	}
}

func TestJobRequest_IdempotencyAndLock(t *testing.T) {
	r := naokifileenqueue.JobRequest{RepositoryID: "repo-1", IdempotencySuffix: "abc123"}
	if got := r.IdempotencyKey(); got != "repo:repo-1:naokifile-evaluation:abc123" {
		t.Fatalf("idem = %q", got)
	}
	rOrg := naokifileenqueue.JobRequest{
		JobConfiguration:  jobenqueue.JobConfiguration{OrgID: "org-1"},
		RepositoryID:      "repo-1",
		IdempotencySuffix: "abc123",
	}
	if got := rOrg.IdempotencyKey(); got != "repo:repo-1:naokifile-evaluation:abc123" {
		t.Fatalf("idem with org on request = %q", got)
	}
	if got := r.LockKey(); got != "repo:repo-1" {
		t.Fatalf("lock = %q", got)
	}
}

type fakeQueue struct {
	enqueues []job.Job
}

func (f *fakeQueue) Enqueue(_ context.Context, j job.Job) (job.Job, error) {
	j.ID = "job-" + j.Idempotency
	f.enqueues = append(f.enqueues, j)
	return j, nil
}
func (*fakeQueue) Claim(context.Context, string, []job.Kind) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (*fakeQueue) ClaimCapped(context.Context, string, job.Kind, job.Caps) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (*fakeQueue) Complete(context.Context, job.Lease, job.LogStatus, string, json.RawMessage) error {
	panic("unused")
}
func (*fakeQueue) Fail(context.Context, job.Lease, string, time.Time) error      { panic("unused") }
func (*fakeQueue) Cancel(context.Context, string) error                          { panic("unused") }
func (*fakeQueue) ListByKeys(context.Context, []string, bool) ([]job.Job, error) { return nil, nil }
func (*fakeQueue) GetByID(context.Context, string) (*job.Job, error)             { panic("unused") }
func (*fakeQueue) GetByIDs(context.Context, []string) (map[string]*job.Job, error) {
	return map[string]*job.Job{}, nil
}
func (*fakeQueue) Snooze(context.Context, job.Lease, string, time.Time) error { panic("unused") }
func (*fakeQueue) TouchActivityBatch(context.Context, []string) error         { return nil }

func TestJobRequest_Dispatch(t *testing.T) {
	fq := &fakeQueue{}
	svc := jobdispatch.New(fq, nil)
	ctx := currentorganization.WithContextOrganizationID(context.Background(), "org-1")
	stored, err := svc.Enqueue(ctx, naokifileenqueue.JobRequest{RepositoryID: "repo-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 1 || len(fq.enqueues) != 1 {
		t.Fatalf("stored=%d enqueues=%d", len(stored), len(fq.enqueues))
	}
	got := fq.enqueues[0]
	if got.Kind != job.KindNaokifileEvaluation {
		t.Fatalf("kind = %s", got.Kind)
	}
	if got.Idempotency != "org:org-1:repo:repo-1:naokifile-evaluation" {
		t.Fatalf("idem = %q", got.Idempotency)
	}
	if got.OrganizationID != "org-1" {
		t.Fatalf("OrganizationID = %q", got.OrganizationID)
	}
	if got.LockKey != "org:org-1:repo:repo-1" {
		t.Fatalf("lock = %q", got.LockKey)
	}
}
