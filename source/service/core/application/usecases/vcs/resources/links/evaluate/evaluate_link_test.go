package evaluate_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	naokifileenqueue "naokiagents/service/core/application/library/jobenqueue/naokifileevaluation"
	"naokiagents/service/core/application/usecases/testutil"
	evaluate "naokiagents/service/core/application/usecases/vcs/resources/links/evaluate"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/vcs"
)

type fakeJobDispatch struct {
	calls []naokifileenqueue.JobRequest
	err   error
}

func (f *fakeJobDispatch) Enqueue(_ context.Context, reqs ...interfaces.JobEnqueueRequest) ([]job.Job, error) {
	for _, req := range reqs {
		n, ok := req.(naokifileenqueue.JobRequest)
		if !ok {
			return nil, errors.New("unexpected request type")
		}
		f.calls = append(f.calls, n)
	}
	if f.err != nil {
		return nil, f.err
	}
	return []job.Job{{ID: "job-1"}}, nil
}

type fixture struct {
	projects *testutil.MockProjectRepository
	links    *testutil.MockVCSRepositoryLinkRepository
	queue    *testutil.MockJobQueue
	dispatch *fakeJobDispatch
	active   []job.Job
	gotKeys  []string
	useCase  *evaluate.UseCase
}

func newFixture() *fixture {
	f := &fixture{
		projects: &testutil.MockProjectRepository{
			GetByIDFn: func(_ context.Context, id string) (*project.Project, error) {
				switch id {
				case "proj-1":
					return &project.Project{ID: "proj-1", OrganizationID: "org-1"}, nil
				case "proj-2":
					return &project.Project{ID: "proj-2", OrganizationID: "org-1"}, nil
				}
				return nil, nil
			},
		},
		links: &testutil.MockVCSRepositoryLinkRepository{
			GetByIDFn: func(_ context.Context, id string) (*vcs.RepositoryLink, error) {
				if id == "link-1" {
					return &vcs.RepositoryLink{ID: "link-1", ProjectID: "proj-1", RepositoryID: "repo-1"}, nil
				}
				return nil, nil
			},
		},
		dispatch: &fakeJobDispatch{},
	}
	f.queue = &testutil.MockJobQueue{
		ListByKeysFn: func(_ context.Context, keys []string, activeOnly bool) ([]job.Job, error) {
			if !activeOnly {
				return nil, errors.New("expected an active-only listing")
			}
			f.gotKeys = keys
			return f.active, nil
		},
	}
	f.useCase = evaluate.NewUseCase(f.projects, f.links, f.queue, f.dispatch)
	return f
}

func cmd(projectID, linkID string) evaluate.Command {
	return evaluate.Command{ProjectID: projectID, LinkID: linkID, AccountID: "acc-1"}
}

func TestExecute_EnqueuesEvaluationForRepoAndOrg(t *testing.T) {
	f := newFixture()
	resp, err := f.useCase.Execute(context.Background(), cmd("proj-1", "link-1"))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if resp.Status != evaluate.StatusQueued {
		t.Fatalf("status = %q, want %q", resp.Status, evaluate.StatusQueued)
	}
	if want := []string{job.RepositoryKey("repo-1")}; !slices.Equal(f.gotKeys, want) {
		t.Fatalf("active lookup keys = %v, want %v", f.gotKeys, want)
	}
	if len(f.dispatch.calls) != 1 {
		t.Fatalf("enqueues = %d, want 1", len(f.dispatch.calls))
	}
	got := f.dispatch.calls[0]
	if got.RepositoryID != "repo-1" {
		t.Errorf("repository = %q, want repo-1", got.RepositoryID)
	}
	if got.OrgID != "org-1" {
		t.Errorf("org = %q, want org-1", got.OrgID)
	}
	if !strings.HasPrefix(got.IdempotencySuffix, "retry-") {
		t.Errorf("idempotency suffix = %q, want a retry-* suffix", got.IdempotencySuffix)
	}
}

func TestExecute_EachRetryIsANewJob(t *testing.T) {
	f := newFixture()
	for range 2 {
		if _, err := f.useCase.Execute(context.Background(), cmd("proj-1", "link-1")); err != nil {
			t.Fatalf("Execute: %v", err)
		}
	}
	if len(f.dispatch.calls) != 2 {
		t.Fatalf("enqueues = %d, want 2", len(f.dispatch.calls))
	}
	if a, b := f.dispatch.calls[0].IdempotencyKey(), f.dispatch.calls[1].IdempotencyKey(); a == b {
		t.Fatalf("retries share idempotency key %q", a)
	}
}

func TestExecute_LinkOfAnotherProjectIsNotFound(t *testing.T) {
	f := newFixture()
	_, err := f.useCase.Execute(context.Background(), cmd("proj-2", "link-1"))
	if !errors.Is(err, evaluate.ErrLinkNotFound) {
		t.Fatalf("err = %v, want ErrLinkNotFound", err)
	}
	if len(f.dispatch.calls) != 0 {
		t.Fatalf("enqueued %d jobs for a foreign link", len(f.dispatch.calls))
	}
}

func TestExecute_UnknownLinkIsNotFound(t *testing.T) {
	f := newFixture()
	_, err := f.useCase.Execute(context.Background(), cmd("proj-1", "link-x"))
	if !errors.Is(err, evaluate.ErrLinkNotFound) {
		t.Fatalf("err = %v, want ErrLinkNotFound", err)
	}
}

func TestExecute_UnknownProjectIsNotFound(t *testing.T) {
	f := newFixture()
	_, err := f.useCase.Execute(context.Background(), cmd("proj-x", "link-1"))
	if !errors.Is(err, evaluate.ErrProjectNotFound) {
		t.Fatalf("err = %v, want ErrProjectNotFound", err)
	}
}

func TestExecute_AlreadyRunningDoesNotEnqueue(t *testing.T) {
	for _, status := range []job.Status{job.StatusQueued, job.StatusRunning} {
		t.Run(string(status), func(t *testing.T) {
			f := newFixture()
			f.active = []job.Job{{
				ID: "job-9", Kind: job.KindNaokifileEvaluation, Status: status,
				OrganizationID: "org-1", Keys: []string{job.RepositoryKey("repo-1")},
			}}
			resp, err := f.useCase.Execute(context.Background(), cmd("proj-1", "link-1"))
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if resp.Status != evaluate.StatusAlreadyRunning {
				t.Fatalf("status = %q, want %q", resp.Status, evaluate.StatusAlreadyRunning)
			}
			if len(f.dispatch.calls) != 0 {
				t.Fatalf("enqueued %d jobs while one was active", len(f.dispatch.calls))
			}
		})
	}
}

// Other jobs carry the repository key too, and an evaluation of the same
// repository for another organization runs under its own lock.
func TestExecute_UnrelatedActiveJobsDoNotBlock(t *testing.T) {
	f := newFixture()
	f.active = []job.Job{
		{ID: "job-1", Kind: job.KindRepositoryInitialization, Status: job.StatusRunning, OrganizationID: "org-1"},
		{ID: "job-2", Kind: job.KindNaokifileEvaluation, Status: job.StatusRunning, OrganizationID: "org-2"},
	}
	resp, err := f.useCase.Execute(context.Background(), cmd("proj-1", "link-1"))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if resp.Status != evaluate.StatusQueued || len(f.dispatch.calls) != 1 {
		t.Fatalf("status = %q, enqueues = %d; want QUEUED and 1", resp.Status, len(f.dispatch.calls))
	}
}

func TestExecute_EnqueueErrorPropagates(t *testing.T) {
	f := newFixture()
	f.dispatch.err = errors.New("queue down")
	if _, err := f.useCase.Execute(context.Background(), cmd("proj-1", "link-1")); err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_RequiresIDs(t *testing.T) {
	f := newFixture()
	if _, err := f.useCase.Execute(context.Background(), evaluate.Command{ProjectID: "proj-1", LinkID: "link-1"}); err == nil {
		t.Fatal("expected error without account id")
	}
}
