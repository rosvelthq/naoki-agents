package push_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	naokifileenqueue "naokiagents/service/core/application/library/jobenqueue/naokifileevaluation"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/push"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/vcs"
)

func baseCmd() push.Command {
	return push.Command{
		Provider:       vcs.ProviderGitHub,
		InstallationID: "12345",
		RepositoryRID:  9876,
		RepoFullName:   "octo/nine",
		Ref:            "refs/heads/main",
		HeadSHA:        "abc123",
		PusherLogin:    "pusher",
		Forced:         false,
		DeliveryID:     "delivery-1",
	}
}

func TestExecute_Success(t *testing.T) {
	uc := push.NewUseCase(nil, nil, nil, nil, nil)
	_, err := uc.Execute(context.Background(), baseCmd())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
}

func TestExecute_RejectsMissingRepo(t *testing.T) {
	uc := push.NewUseCase(nil, nil, nil, nil, nil)
	cmd := baseCmd()
	cmd.RepoFullName = ""
	if _, err := uc.Execute(context.Background(), cmd); err == nil {
		t.Fatal("expected error for missing repo")
	}
}

func TestExecute_RejectsMissingRef(t *testing.T) {
	uc := push.NewUseCase(nil, nil, nil, nil, nil)
	cmd := baseCmd()
	cmd.Ref = ""
	if _, err := uc.Execute(context.Background(), cmd); err == nil {
		t.Fatal("expected error for missing ref")
	}
}

type stubDispatcher struct {
	calls int
	err   error
}

func (s *stubDispatcher) Dispatch(ctx context.Context, cmd push.Command) error {
	_ = ctx
	_ = cmd
	s.calls++
	return s.err
}

func TestExecute_UsesDispatcherWhenSet(t *testing.T) {
	d := &stubDispatcher{}
	uc := push.NewUseCase(d, nil, nil, nil, nil)
	if _, err := uc.Execute(context.Background(), baseCmd()); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if d.calls != 1 {
		t.Fatalf("dispatcher calls: want1 got %d", d.calls)
	}
}

func TestExecute_PropagatesDispatcherError(t *testing.T) {
	want := errors.New("boom")
	d := &stubDispatcher{err: want}
	uc := push.NewUseCase(d, nil, nil, nil, nil)
	_, err := uc.Execute(context.Background(), baseCmd())
	if !errors.Is(err, want) {
		t.Fatalf("want %v, got %v", want, err)
	}
}

// IP-184/10 — re-evaluate on default-branch push

type fakeJobDispatch struct {
	calls []naokifileenqueue.JobRequest
	err   error
}

func (f *fakeJobDispatch) Enqueue(_ context.Context, reqs ...interfaces.JobEnqueueRequest) ([]job.Job, error) {
	for _, req := range reqs {
		if n, ok := req.(naokifileenqueue.JobRequest); ok {
			f.calls = append(f.calls, n)
		}
	}
	if f.err != nil {
		return nil, f.err
	}
	id := "job-1"
	if len(f.calls) > 0 && f.calls[len(f.calls)-1].IdempotencySuffix != "" {
		id = "job-" + f.calls[len(f.calls)-1].IdempotencySuffix
	}
	return []job.Job{{ID: id}}, nil
}

type reevalFixture struct {
	uc            *push.UseCase
	installations *testutil.MockVCSInstallationRepository
	repos         *testutil.MockVCSRepositoryRepository
	linkLookup    *stubLinkLookup
	enqueue       *fakeJobDispatch
}

type stubLinkLookup struct {
	orgIDs []string
	err    error
}

func (s *stubLinkLookup) ListOrganizationIDsByRepositoryID(_ context.Context, repositoryID string) ([]string, error) {
	if s.err != nil {
		return nil, s.err
	}
	if len(s.orgIDs) == 0 {
		return []string{"org-1"}, nil
	}
	return s.orgIDs, nil
}

func newReevalFixture() *reevalFixture {
	insts := &testutil.MockVCSInstallationRepository{
		GetByInstallationRIDFn: func(_ context.Context, _ vcs.ProviderKind, rid string) (*vcs.Installation, error) {
			if rid != "12345" {
				return nil, nil
			}
			return &vcs.Installation{ID: "inst-uuid", InstallationRID: "12345"}, nil
		},
	}
	repos := &testutil.MockVCSRepositoryRepository{
		GetByInstallationAndRIDFn: func(_ context.Context, instID string, rid int64) (*vcs.Repository, error) {
			if instID != "inst-uuid" || rid != 9876 {
				return nil, nil
			}
			return &vcs.Repository{ID: "repo-uuid", FullName: "octo/nine", DefaultBranch: "main"}, nil
		},
	}
	enqueue := &fakeJobDispatch{}
	linkLookup := &stubLinkLookup{}
	uc := push.NewUseCase(nil, insts, repos, linkLookup, enqueue)
	return &reevalFixture{uc: uc, installations: insts, repos: repos, linkLookup: linkLookup, enqueue: enqueue}
}

func TestExecute_DefaultBranchPush_EnqueuesWithSHASuffix(t *testing.T) {
	f := newReevalFixture()
	if _, err := f.uc.Execute(context.Background(), baseCmd()); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(f.enqueue.calls) != 1 {
		t.Fatalf("enqueue calls = %d, want 1", len(f.enqueue.calls))
	}
	got := f.enqueue.calls[0]
	if got.RepositoryID != "repo-uuid" {
		t.Errorf("RepositoryID = %q, want repo-uuid", got.RepositoryID)
	}
	if got.OrganizationID() != "org-1" {
		t.Errorf("OrganizationID = %q, want org-1", got.OrganizationID())
	}
	if got.IdempotencySuffix != "abc123" {
		t.Errorf("IdempotencySuffix = %q, want abc123", got.IdempotencySuffix)
	}
}

func TestExecute_FeatureBranchPush_DoesNotEnqueue(t *testing.T) {
	f := newReevalFixture()
	cmd := baseCmd()
	cmd.Ref = "refs/heads/feature/x"
	if _, err := f.uc.Execute(context.Background(), cmd); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(f.enqueue.calls) != 0 {
		t.Errorf("enqueue calls = %d, want 0", len(f.enqueue.calls))
	}
}

func TestExecute_UnknownRepo_NoEnqueue_NoError(t *testing.T) {
	f := newReevalFixture()
	cmd := baseCmd()
	cmd.RepositoryRID = 99999 // not in fake
	if _, err := f.uc.Execute(context.Background(), cmd); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(f.enqueue.calls) != 0 {
		t.Errorf("enqueue calls = %d, want 0", len(f.enqueue.calls))
	}
}

func TestExecute_UnknownInstallation_NoEnqueue_NoError(t *testing.T) {
	f := newReevalFixture()
	cmd := baseCmd()
	cmd.InstallationID = "55555"
	if _, err := f.uc.Execute(context.Background(), cmd); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(f.enqueue.calls) != 0 {
		t.Errorf("enqueue calls = %d, want 0", len(f.enqueue.calls))
	}
}

func TestExecute_TwoDistinctSHAs_TwoEnqueues(t *testing.T) {
	f := newReevalFixture()
	for _, sha := range []string{"sha-a", "sha-b"} {
		cmd := baseCmd()
		cmd.HeadSHA = sha
		if _, err := f.uc.Execute(context.Background(), cmd); err != nil {
			t.Fatalf("Execute %s: %v", sha, err)
		}
	}
	if len(f.enqueue.calls) != 2 {
		t.Fatalf("enqueue calls = %d, want 2", len(f.enqueue.calls))
	}
	if f.enqueue.calls[0].IdempotencySuffix != "sha-a" || f.enqueue.calls[1].IdempotencySuffix != "sha-b" {
		t.Errorf("suffixes = [%q, %q]", f.enqueue.calls[0].IdempotencySuffix, f.enqueue.calls[1].IdempotencySuffix)
	}
}

func TestExecute_MissingRID_NoEnqueue(t *testing.T) {
	f := newReevalFixture()
	cmd := baseCmd()
	cmd.RepositoryRID = 0
	if _, err := f.uc.Execute(context.Background(), cmd); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(f.enqueue.calls) != 0 {
		t.Errorf("enqueue calls = %d, want 0", len(f.enqueue.calls))
	}
}
