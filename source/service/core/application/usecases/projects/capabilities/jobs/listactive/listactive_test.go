package listactive_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	listactive "naokiagents/service/core/application/usecases/projects/capabilities/jobs/listactive"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

// fakeQueue is a local [output.JobQueue] double — only ListActiveByProjectID
// is exercised; the rest panic to flag unexpected use.
type fakeQueue struct {
	byProject map[string][]job.Job
	err       error
	gotID     string
}

func (f *fakeQueue) ListActiveByProjectID(_ context.Context, projectID string) ([]job.Job, error) {
	f.gotID = projectID
	if f.err != nil {
		return nil, f.err
	}
	return f.byProject[projectID], nil
}

func (*fakeQueue) Enqueue(context.Context, job.Job) (job.Job, error) { panic("unused") }
func (*fakeQueue) Claim(context.Context, string, []job.Kind) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (*fakeQueue) Complete(context.Context, string, job.LogStatus, string, json.RawMessage) error {
	panic("unused")
}
func (*fakeQueue) Fail(context.Context, string, string, time.Time) error     { panic("unused") }
func (*fakeQueue) Snooze(context.Context, string, string, time.Time) error   { panic("unused") }
func (*fakeQueue) Cancel(context.Context, string) error                      { panic("unused") }
func (*fakeQueue) ListByTicketID(context.Context, string) ([]job.Job, error) { panic("unused") }
func (*fakeQueue) GetByID(context.Context, string) (*job.Job, error)         { panic("unused") }
func (*fakeQueue) GetByIDs(context.Context, []string) (map[string]*job.Job, error) {
	panic("unused")
}
func (*fakeQueue) TouchActivityBatch(context.Context, []string) error { panic("unused") }

var _ output.JobQueue = (*fakeQueue)(nil)

func TestExecute_MapsActiveJobs(t *testing.T) {
	created := time.Date(2026, 6, 28, 10, 0, 0, 0, time.UTC)
	fq := &fakeQueue{byProject: map[string][]job.Job{
		"p-1": {
			{ID: "job-init", Kind: job.KindRepositoryInitialization, Status: job.StatusRunning, CreatedAt: created},
			{ID: "job-eval", Kind: job.KindNaokifileEvaluation, Status: job.StatusQueued, CreatedAt: created},
		},
	}}

	uc := listactive.NewUseCase(fq)
	resp, err := uc.Execute(context.Background(), listactive.Command{ProjectID: "p-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fq.gotID != "p-1" {
		t.Fatalf("queried project = %q, want p-1", fq.gotID)
	}
	if len(resp.Jobs) != 2 {
		t.Fatalf("expected 2 jobs, got %d: %+v", len(resp.Jobs), resp.Jobs)
	}
	if resp.Jobs[0].ID != "job-init" || resp.Jobs[0].Kind != "REPOSITORY_INITIALIZATION" || resp.Jobs[0].Status != "RUNNING" {
		t.Fatalf("job[0] = %+v", resp.Jobs[0])
	}
	if resp.Jobs[1].Kind != "NAOKIFILE_EVALUATION" || resp.Jobs[1].Status != "QUEUED" {
		t.Fatalf("job[1] = %+v", resp.Jobs[1])
	}
}

func TestExecute_EmptyWhenNoneRunning(t *testing.T) {
	uc := listactive.NewUseCase(&fakeQueue{byProject: map[string][]job.Job{}})
	resp, err := uc.Execute(context.Background(), listactive.Command{ProjectID: "p-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Jobs) != 0 {
		t.Fatalf("expected no jobs, got %d", len(resp.Jobs))
	}
}

func TestExecute_RequiresProjectID(t *testing.T) {
	uc := listactive.NewUseCase(&fakeQueue{})
	if _, err := uc.Execute(context.Background(), listactive.Command{}); err == nil {
		t.Fatal("expected error for empty project id, got nil")
	}
}

func TestExecute_PropagatesQueueError(t *testing.T) {
	uc := listactive.NewUseCase(&fakeQueue{err: errors.New("db down")})
	if _, err := uc.Execute(context.Background(), listactive.Command{ProjectID: "p-1"}); err == nil {
		t.Fatal("expected error, got nil")
	}
}
