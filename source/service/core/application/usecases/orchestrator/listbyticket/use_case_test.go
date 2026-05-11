package listbyticket

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"naokiagents/service/core/domain/job"
	jobqueuemock "naokiagents/service/core/ports/output"
)

// lightweight stub — the mock adapter has its own go.mod, importing it
// here would require adding a replace directive to the application mod.
// A tiny in-test double is simpler.
type fakeQueue struct {
	jobs []job.Job
	err  error
}

func (f fakeQueue) Enqueue(context.Context, job.Job) (job.Job, error)          { panic("unused") }
func (f fakeQueue) Claim(context.Context, string, []job.Kind) (job.Job, job.JobLog, error) { panic("unused") }
func (f fakeQueue) Complete(context.Context, string, job.LogStatus, string, json.RawMessage) error {
	panic("unused")
}
func (f fakeQueue) Fail(context.Context, string, string, time.Time) error                { panic("unused") }
func (f fakeQueue) Cancel(context.Context, string) error                      { panic("unused") }
func (f fakeQueue) ListByTicketID(context.Context, string) ([]job.Job, error) { return f.jobs, f.err }
func (f fakeQueue) GetByID(context.Context, string) (*job.Job, error)         { panic("unused") }
func (f fakeQueue) Snooze(context.Context, string, string, time.Time) error    { panic("unused") }

var _ jobqueuemock.JobQueue = fakeQueue{}

func TestExecute_EmptyTicketID(t *testing.T) {
	uc := NewUseCase(fakeQueue{})
	_, err := uc.Execute(context.Background(), Command{OrganizationID: "o"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_ShapesRows(t *testing.T) {
	started := time.Date(2026, 4, 22, 10, 0, 0, 0, time.UTC)
	q := fakeQueue{jobs: []job.Job{
		{ID: "j1", Kind: job.KindEvaluation, Status: job.StatusFinished, Attempt: 1, MaxAttempts: 3, CreatedAt: started},
		{ID: "j0", Kind: job.KindEvaluation, Status: job.StatusQueued, Attempt: 3, MaxAttempts: 3, CreatedAt: started.Add(-time.Hour)},
	}}
	uc := NewUseCase(q)
	resp, err := uc.Execute(context.Background(), Command{OrganizationID: "o", TicketID: "tk-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Items) != 2 {
		t.Fatalf("len items = %d", len(resp.Items))
	}
	if resp.Items[0].ID != "j1" || resp.Items[0].Status != "FINISHED" {
		t.Errorf("unexpected item[0]: %+v", resp.Items[0])
	}
}
