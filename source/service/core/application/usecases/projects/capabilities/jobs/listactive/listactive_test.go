package listactive_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"naokiagents/service/core/application/library/jobenqueue/naokifileevaluation"
	"naokiagents/service/core/application/library/jobenqueue/repositoryinitialization"
	listactive "naokiagents/service/core/application/usecases/projects/capabilities/jobs/listactive"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// fakeQueue is a local [output.JobQueue] double that matches by key the way
// the real queues do. Only ListByKeys is exercised; the rest panic to flag
// unexpected use.
type fakeQueue struct {
	jobs    []job.Job
	err     error
	gotKeys []string
}

func (f *fakeQueue) ListByKeys(_ context.Context, keys []string, activeOnly bool) ([]job.Job, error) {
	f.gotKeys = keys
	if f.err != nil {
		return nil, f.err
	}
	var out []job.Job
	for _, j := range f.jobs {
		if activeOnly && j.Status.IsTerminal() {
			continue
		}
		for _, k := range j.Keys {
			if slices.Contains(keys, k) {
				out = append(out, j)
				break
			}
		}
	}
	return out, nil
}

func (*fakeQueue) Enqueue(context.Context, job.Job) (job.Job, error) { panic("unused") }
func (*fakeQueue) Claim(context.Context, string, []job.Kind) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (*fakeQueue) ClaimCapped(context.Context, string, job.Kind, job.Caps) (job.Job, job.JobLog, error) {
	return job.Job{}, job.JobLog{}, output.ErrNoJob
}
func (*fakeQueue) Complete(context.Context, job.Lease, job.LogStatus, string, json.RawMessage) error {
	panic("unused")
}
func (*fakeQueue) Fail(context.Context, job.Lease, string, time.Time) error   { panic("unused") }
func (*fakeQueue) Snooze(context.Context, job.Lease, string, time.Time) error { panic("unused") }
func (*fakeQueue) Cancel(context.Context, string) error                       { panic("unused") }
func (*fakeQueue) GetByID(context.Context, string) (*job.Job, error)          { panic("unused") }
func (*fakeQueue) GetByIDs(context.Context, []string) (map[string]*job.Job, error) {
	panic("unused")
}
func (*fakeQueue) TouchActivityBatch(context.Context, []string) error { panic("unused") }

var _ output.JobQueue = (*fakeQueue)(nil)

// links serves the repositories linked to each project.
func links(byProject map[string][]string) *testutil.MockVCSRepositoryLinkRepository {
	return &testutil.MockVCSRepositoryLinkRepository{
		ListByProjectFn: func(_ context.Context, projectID string) ([]vcs.RepositoryLink, error) {
			var out []vcs.RepositoryLink
			for _, id := range byProject[projectID] {
				out = append(out, vcs.RepositoryLink{ProjectID: projectID, RepositoryID: id})
			}
			return out, nil
		},
	}
}

func TestExecute_FindsJobsByProjectKeyAndByLinkedRepositoryKey(t *testing.T) {
	created := time.Date(2026, 6, 28, 10, 0, 0, 0, time.UTC)
	fq := &fakeQueue{jobs: []job.Job{
		{ID: "job-init", Kind: job.KindRepositoryInitialization, Status: job.StatusRunning, CreatedAt: created,
			Keys: repositoryinitialization.JobRequest{ProjectID: "p-1"}.Keys()},
		{ID: "job-eval", Kind: job.KindNaokifileEvaluation, Status: job.StatusQueued, CreatedAt: created,
			Keys: naokifileevaluation.JobRequest{RepositoryID: "r-1"}.Keys()},
		{ID: "job-other-project", Kind: job.KindRepositoryInitialization, Status: job.StatusRunning, CreatedAt: created,
			Keys: repositoryinitialization.JobRequest{ProjectID: "p-2"}.Keys()},
		{ID: "job-other-repo", Kind: job.KindNaokifileEvaluation, Status: job.StatusQueued, CreatedAt: created,
			Keys: naokifileevaluation.JobRequest{RepositoryID: "r-9"}.Keys()},
		{ID: "job-closed", Kind: job.KindRepositoryInitialization, Status: job.StatusFinished, CreatedAt: created,
			Keys: repositoryinitialization.JobRequest{ProjectID: "p-1"}.Keys()},
	}}

	uc := listactive.NewUseCase(fq, links(map[string][]string{"p-1": {"r-1"}, "p-2": {"r-9"}}))
	resp, err := uc.Execute(context.Background(), listactive.Command{ProjectID: "p-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got []string
	for _, v := range resp.Jobs {
		got = append(got, v.ID)
	}
	slices.Sort(got)
	if want := []string{"job-eval", "job-init"}; !slices.Equal(got, want) {
		t.Fatalf("jobs = %v, want %v", got, want)
	}
	for _, v := range resp.Jobs {
		switch v.ID {
		case "job-init":
			if v.Kind != "REPOSITORY_INITIALIZATION" || v.Status != "RUNNING" || !v.CreatedAt.Equal(created) {
				t.Fatalf("job-init = %+v", v)
			}
		case "job-eval":
			if v.Kind != "NAOKIFILE_EVALUATION" || v.Status != "QUEUED" {
				t.Fatalf("job-eval = %+v", v)
			}
		}
	}
}

// Only the kinds the panel follows: an environment boot also carries the
// project key and stays out, as before keys existed.
func TestExecute_OnlyThePanelKinds(t *testing.T) {
	fq := &fakeQueue{jobs: []job.Job{
		{ID: "job-env", Kind: job.KindEnvironmentBoot, Status: job.StatusQueued, Keys: []string{job.ProjectKey("p-1")}},
		{ID: "job-init", Kind: job.KindRepositoryInitialization, Status: job.StatusQueued, Keys: []string{job.ProjectKey("p-1")}},
	}}
	uc := listactive.NewUseCase(fq, links(nil))
	resp, err := uc.Execute(context.Background(), listactive.Command{ProjectID: "p-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Jobs) != 1 || resp.Jobs[0].ID != "job-init" {
		t.Fatalf("jobs = %+v, want only job-init", resp.Jobs)
	}
}

func TestExecute_EmptyWhenNoneRunning(t *testing.T) {
	uc := listactive.NewUseCase(&fakeQueue{}, links(map[string][]string{"p-1": {"r-1"}}))
	resp, err := uc.Execute(context.Background(), listactive.Command{ProjectID: "p-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Jobs) != 0 {
		t.Fatalf("expected no jobs, got %d", len(resp.Jobs))
	}
}

func TestExecute_RequiresProjectID(t *testing.T) {
	uc := listactive.NewUseCase(&fakeQueue{}, links(nil))
	if _, err := uc.Execute(context.Background(), listactive.Command{}); err == nil {
		t.Fatal("expected error for empty project id, got nil")
	}
}

func TestExecute_PropagatesQueueError(t *testing.T) {
	uc := listactive.NewUseCase(&fakeQueue{err: errors.New("db down")}, links(nil))
	if _, err := uc.Execute(context.Background(), listactive.Command{ProjectID: "p-1"}); err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_PropagatesLinksError(t *testing.T) {
	fq := &fakeQueue{}
	failing := &testutil.MockVCSRepositoryLinkRepository{
		ListByProjectFn: func(context.Context, string) ([]vcs.RepositoryLink, error) {
			return nil, errors.New("db down")
		},
	}
	uc := listactive.NewUseCase(fq, failing)
	if _, err := uc.Execute(context.Background(), listactive.Command{ProjectID: "p-1"}); err == nil {
		t.Fatal("expected error, got nil")
	}
	if fq.gotKeys != nil {
		t.Fatalf("queue was queried with %v after the links failed", fq.gotKeys)
	}
}
