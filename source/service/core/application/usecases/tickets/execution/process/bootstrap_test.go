package process

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	resolveenv "naokiagents/service/core/application/services/projects"
	"naokiagents/service/core/application/usecases/workspace/bootstrap"
	"naokiagents/service/core/application/usecases/workspace/posix_shell_steps"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// --- fake ContainerRuntime ---

// bfRuntime is a ContainerRuntime stub for bootstrap tests. It maps
// workspace short names (from Labels["naoki.workspace"]) to the container
// IDs it creates, and can be configured to fail the clone Exec for one
// named workspace.
type bfRuntime struct {
	mu          sync.Mutex
	nextID      int
	wsToID      map[string]string
	stopped     []string
	removed     []string
	failCloneWS string // workspace short name whose clone should fail
}

func (f *bfRuntime) Create(_ context.Context, cfg output.ContainerConfig) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	id := fmt.Sprintf("bfc-%d", f.nextID)
	if ws, ok := cfg.Labels["naoki.workspace"]; ok {
		if f.wsToID == nil {
			f.wsToID = make(map[string]string)
		}
		f.wsToID[ws] = id
	}
	return id, nil
}

func (f *bfRuntime) Start(_ context.Context, _ string) error { return nil }

func (f *bfRuntime) Stop(_ context.Context, id string, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped = append(f.stopped, id)
	return nil
}

func (f *bfRuntime) Remove(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed = append(f.removed, id)
	return nil
}

func (f *bfRuntime) Exec(_ context.Context, containerID string, cmd []string, _ string) (output.ExecResult, error) {
	f.mu.Lock()
	failID := f.wsToID[f.failCloneWS]
	f.mu.Unlock()

	// Fail clone for the designated workspace.
	if containerID == failID && len(cmd) >= 2 && cmd[0] == "git" && cmd[1] == "clone" {
		return output.ExecResult{ExitCode: 1, Stderr: "simulated clone failure for " + f.failCloneWS}, nil
	}
	// git rev-parse HEAD → return a fixed SHA.
	if len(cmd) >= 2 && cmd[0] == "git" && cmd[len(cmd)-1] == "HEAD" {
		return output.ExecResult{ExitCode: 0, Stdout: "aabbccdd\n"}, nil
	}
	return output.ExecResult{ExitCode: 0}, nil
}

func (*bfRuntime) CopyTo(_ context.Context, _, _, _ string) error   { return nil }
func (*bfRuntime) CopyFrom(_ context.Context, _, _, _ string) error { return nil }
func (*bfRuntime) Logs(_ context.Context, _ string) (io.ReadCloser, io.ReadCloser, error) {
	return nil, nil, nil
}
func (*bfRuntime) List(_ context.Context, _ map[string]string) ([]output.ContainerInfo, error) {
	return nil, nil
}

// --- fake VCSProvider ---

// bfProvider returns a predictable clone URL and panics on all other calls.
type bfProvider struct{}

func (*bfProvider) InstallationCloneURL(_ context.Context, owner, repo string) (string, error) {
	return "https://example.com/" + owner + "/" + repo + ".git", nil
}
func (*bfProvider) GetDefaultBranch(_ context.Context, _, _ string) (string, error) {
	panic("unused")
}
func (*bfProvider) CreateBranch(_ context.Context, _, _, _, _ string) error { panic("unused") }
func (*bfProvider) DeleteBranch(_ context.Context, _, _, _ string) error    { panic("unused") }
func (*bfProvider) GetLatestCommit(_ context.Context, _, _, _ string) (*vcs.Commit, error) {
	panic("unused")
}
func (*bfProvider) CreatePR(_ context.Context, _, _ string, _ vcs.CreatePRInput) (*vcs.PullRequest, error) {
	panic("unused")
}
func (*bfProvider) UpdatePR(_ context.Context, _, _ string, _ int, _ vcs.UpdatePRInput) error {
	panic("unused")
}
func (*bfProvider) MergePR(_ context.Context, _, _ string, _ int, _ vcs.MergeMethod) error {
	panic("unused")
}
func (*bfProvider) ClosePR(_ context.Context, _, _ string, _ int) error { panic("unused") }
func (*bfProvider) ListPRFiles(_ context.Context, _, _ string, _ int) ([]vcs.PRFile, error) {
	panic("unused")
}
func (*bfProvider) CreateReview(_ context.Context, _, _ string, _ int, _ vcs.CreateReviewInput) error {
	panic("unused")
}
func (*bfProvider) ListReviews(_ context.Context, _, _ string, _ int) ([]vcs.Review, error) {
	panic("unused")
}
func (*bfProvider) ReplyToReviewComment(_ context.Context, _, _ string, _ int, _ int64, _ string) error {
	panic("unused")
}
func (*bfProvider) GetIssue(_ context.Context, _, _ string, _ int) (*vcs.Issue, error) {
	panic("unused")
}
func (*bfProvider) ListIssueComments(_ context.Context, _, _ string, _ int) ([]vcs.IssueComment, error) {
	panic("unused")
}
func (*bfProvider) CreateIssueComment(_ context.Context, _, _ string, _ int, _ string) (*vcs.IssueComment, error) {
	panic("unused")
}
func (*bfProvider) ListTree(_ context.Context, _, _, _, _ string, _ bool) ([]vcs.TreeEntry, error) {
	panic("unused")
}
func (*bfProvider) GetFileContent(_ context.Context, _, _, _, _ string) ([]byte, error) {
	panic("unused")
}
func (*bfProvider) TarballAt(_ context.Context, _, _, _ string) (io.ReadCloser, error) {
	panic("unused")
}
func (*bfProvider) CreateRepository(_ context.Context, _ string, _ vcs.CreateRepoInput) (*vcs.CreatedRepo, error) {
	panic("unused")
}

// --- helpers ---

func testWorkspaceEnv(owner, name string) workspaceEnv {
	return workspaceEnv{
		repo:            vcs.Repository{ID: name + "-id", FullName: owner + "/" + name},
		owner:           owner,
		name:            name,
		shortName:       name,
		branch:          "main",
		provider:        &bfProvider{},
		installationRID: "inst-1",
		build: &repoimagebuild.Build{
			Status: repoimagebuild.StatusSucceeded,
			Digest: "sha256:test",
		},
		naoki: naokifile.Naokifile{},
		env:   &resolveenv.ResolvedRuntime{},
	}
}

func testUseCase(rt output.ContainerRuntime) *UseCase {
	return &UseCase{
		runtime: rt,
		bootUC:  bootstrap.NewUseCase(rt),
		shellUC: posix_shell_steps.NewUseCase(rt),
		cfg:     Config{}.withDefaults(),
		log:     output.Discard,
	}
}

// --- tests ---

// TestBootstrapWorkspaces_FailedCloneClosesAll verifies that when one of
// three parallel bootstraps fails on clone, all three containers (the two
// that succeeded and the one that failed) are stopped and removed.
func TestBootstrapWorkspaces_FailedCloneClosesAll(t *testing.T) {
	rt := &bfRuntime{failCloneWS: "repo-b"}
	u := testUseCase(rt)

	r := &resolved{
		ticket: &ticket.Ticket{ID: "t-1"},
		workspaces: []workspaceEnv{
			testWorkspaceEnv("acme", "repo-a"),
			testWorkspaceEnv("acme", "repo-b"),
			testWorkspaceEnv("acme", "repo-c"),
		},
	}

	_, err := u.bootstrapWorkspaces(
		context.Background(),
		Command{JobID: "job-1"},
		r, ticketexecution.Attempt{}, "naoki/exec/t-1/1",
	)

	if err == nil {
		t.Fatal("expected error from clone failure, got nil")
	}
	if !strings.Contains(err.Error(), "repo-b") {
		t.Errorf("error %q should name the failing repo 'repo-b'", err.Error())
	}

	rt.mu.Lock()
	nStopped := len(rt.stopped)
	nRemoved := len(rt.removed)
	rt.mu.Unlock()

	if nStopped != 3 {
		t.Errorf("Stop called %d times, want 3 (all containers)", nStopped)
	}
	if nRemoved != 3 {
		t.Errorf("Remove called %d times, want 3 (all containers)", nRemoved)
	}
}

// TestBootstrapWorkspaces_AllSucceed verifies the happy path: three
// workspaces, all clone successfully, all sessions returned.
func TestBootstrapWorkspaces_AllSucceed(t *testing.T) {
	rt := &bfRuntime{}
	u := testUseCase(rt)

	r := &resolved{
		ticket: &ticket.Ticket{ID: "t-1"},
		workspaces: []workspaceEnv{
			testWorkspaceEnv("acme", "repo-a"),
			testWorkspaceEnv("acme", "repo-b"),
			testWorkspaceEnv("acme", "repo-c"),
		},
	}

	sessions, err := u.bootstrapWorkspaces(
		context.Background(),
		Command{JobID: "job-1"},
		r, ticketexecution.Attempt{}, "naoki/exec/t-1/1",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(sessions) != 3 {
		t.Errorf("got %d sessions, want 3", len(sessions))
	}
	for _, s := range sessions {
		if s.baseSHA != "aabbccdd" {
			t.Errorf("session %s baseSHA = %q, want aabbccdd", s.env.shortName, s.baseSHA)
		}
	}

	// No sessions closed on success.
	rt.mu.Lock()
	nStopped := len(rt.stopped)
	rt.mu.Unlock()
	if nStopped != 0 {
		t.Errorf("Stop called %d times on success, want 0", nStopped)
	}

	// Clean up so we don't leak sessions.
	for _, s := range sessions {
		_ = s.session.Close()
	}
}

// --- seqRuntime for checkoutBranch tests ---

// seqRuntime replays a fixed sequence of ExecResults — used to drive
// specific code paths in checkoutBranch without a full container stack.
type seqRuntime struct {
	mu    sync.Mutex
	calls int
	resps []output.ExecResult
}

func (f *seqRuntime) Exec(_ context.Context, _ string, _ []string, _ string) (output.ExecResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	i := f.calls
	f.calls++
	if i < len(f.resps) {
		return f.resps[i], nil
	}
	return output.ExecResult{ExitCode: 0}, nil
}

// Unused ContainerRuntime methods.
func (*seqRuntime) Create(_ context.Context, _ output.ContainerConfig) (string, error) {
	panic("unused")
}
func (*seqRuntime) Start(_ context.Context, _ string) error                 { panic("unused") }
func (*seqRuntime) Stop(_ context.Context, _ string, _ time.Duration) error { panic("unused") }
func (*seqRuntime) Remove(_ context.Context, _ string) error                { panic("unused") }
func (*seqRuntime) CopyTo(_ context.Context, _, _, _ string) error          { panic("unused") }
func (*seqRuntime) CopyFrom(_ context.Context, _, _, _ string) error        { panic("unused") }
func (*seqRuntime) Logs(_ context.Context, _ string) (io.ReadCloser, io.ReadCloser, error) {
	panic("unused")
}
func (*seqRuntime) List(_ context.Context, _ map[string]string) ([]output.ContainerInfo, error) {
	panic("unused")
}

// TestCheckoutBranch_FreshBranch verifies the happy path: `git checkout -b`
// succeeds on the first try with no fallback.
func TestCheckoutBranch_FreshBranch(t *testing.T) {
	rt := &seqRuntime{resps: []output.ExecResult{
		{ExitCode: 0}, // checkout -b succeeds
	}}
	u := &UseCase{runtime: rt}
	if err := u.checkoutBranch(context.Background(), "c-1", "acme/repo", "naoki/exec/t-1/1"); err != nil {
		t.Fatalf("checkoutBranch: %v", err)
	}
	if rt.calls != 1 {
		t.Errorf("Exec calls = %d, want 1 (no fallback needed)", rt.calls)
	}
}

// TestCheckoutBranch_ExistingRemoteBranch verifies the fallback path: when
// `git checkout -b` fails (branch exists on remote from a prior aborted
// attempt), we fetch then check out from FETCH_HEAD — no error returned and
// exactly 3 Exec calls are made.
func TestCheckoutBranch_ExistingRemoteBranch(t *testing.T) {
	rt := &seqRuntime{resps: []output.ExecResult{
		{ExitCode: 128, Stderr: "fatal: A branch named 'naoki/exec/t-1/1' already exists"},
		{ExitCode: 0}, // fetch succeeds
		{ExitCode: 0}, // checkout -b FETCH_HEAD succeeds
	}}
	u := &UseCase{runtime: rt}
	if err := u.checkoutBranch(context.Background(), "c-1", "acme/repo", "naoki/exec/t-1/1"); err != nil {
		t.Fatalf("checkoutBranch: %v", err)
	}
	if rt.calls != 3 {
		t.Errorf("Exec calls = %d, want 3 (checkout -b, fetch, checkout from FETCH_HEAD)", rt.calls)
	}
}

// TestCheckoutBranch_FetchFails verifies that if both the initial checkout
// and the fetch fail, the original checkout error is surfaced.
func TestCheckoutBranch_FetchFails(t *testing.T) {
	rt := &seqRuntime{resps: []output.ExecResult{
		{ExitCode: 128, Stderr: "branch exists"},
		{ExitCode: 1, Stderr: "no remote branch"},
	}}
	u := &UseCase{runtime: rt}
	err := u.checkoutBranch(context.Background(), "c-1", "acme/repo", "naoki/exec/t-1/1")
	if err == nil {
		t.Fatal("expected error when both checkout and fetch fail")
	}
	if !strings.Contains(err.Error(), "checkout") {
		t.Errorf("error %q should mention checkout", err.Error())
	}
}
