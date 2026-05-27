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
	"naokiagents/service/core/application/usecases/workspace/posix_shell_steps"
	broadcastutil "naokiagents/service/core/application/utilities/broadcast"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// TestStatusForReason locks in the loop-stop → terminal-status mapping
// the apply step relies on. If a new StoppedReason lands without a
// dedicated mapping, the default-Failed case keeps the table honest.
func TestStatusForReason(t *testing.T) {
	cases := []struct {
		reason ticketexecution.StoppedReason
		want   ticketexecution.Status
	}{
		{ticketexecution.StoppedReasonDone, ticketexecution.StatusSucceeded},
		{ticketexecution.StoppedReasonGaveUp, ticketexecution.StatusGaveUp},
		{ticketexecution.StoppedReasonCancelled, ticketexecution.StatusAborted},
		{ticketexecution.StoppedReasonBudgetTokens, ticketexecution.StatusFailed},
		{ticketexecution.StoppedReasonStalled, ticketexecution.StatusFailed},
		{ticketexecution.StoppedReasonProviderError, ticketexecution.StatusFailed},
		{ticketexecution.StoppedReasonToolError, ticketexecution.StatusFailed},
		{ticketexecution.StoppedReasonSetupFailed, ticketexecution.StatusFailed},
		{ticketexecution.StoppedReasonNoRepoImage, ticketexecution.StatusFailed},
	}
	for _, c := range cases {
		if got := statusForReason(c.reason); got != c.want {
			t.Errorf("statusForReason(%q) = %q, want %q", c.reason, got, c.want)
		}
	}
}

// TestSplitFullName covers the owner/name parser used to canonicalize
// vcs.Repository.FullName before passing it to the runtime adapter.
func TestSplitFullName(t *testing.T) {
	cases := []struct {
		in        string
		owner     string
		name      string
		shouldErr bool
	}{
		{"acme/cool-repo", "acme", "cool-repo", false},
		{"acme/sub/path", "acme", "sub/path", false}, // SplitN keeps the rest intact
		{"single", "", "", true},
		{"/missing-owner", "", "", true},
		{"missing-name/", "", "", true},
		{"", "", "", true},
	}
	for _, c := range cases {
		o, n, err := splitFullName(c.in)
		if (err != nil) != c.shouldErr {
			t.Errorf("splitFullName(%q): err = %v, shouldErr = %v", c.in, err, c.shouldErr)
			continue
		}
		if c.shouldErr {
			continue
		}
		if o != c.owner || n != c.name {
			t.Errorf("splitFullName(%q) = (%q, %q), want (%q, %q)", c.in, o, n, c.owner, c.name)
		}
	}
}

// TestSanitizeRepoKey confirms slashes are replaced for filesystem safety.
func TestSanitizeRepoKey(t *testing.T) {
	if got := sanitizeRepoKey("acme/cool-repo"); got != "acme__cool-repo" {
		t.Errorf("got %q, want %q", got, "acme__cool-repo")
	}
}

// TestConfig_DefaultsApplied verifies withDefaults fills the zero
// fields the Execute body relies on.
func TestConfig_DefaultsApplied(t *testing.T) {
	c := Config{}.withDefaults()
	if c.CPUCores == 0 || c.MemoryBytes == 0 || c.DiskSizeBytes == 0 || c.SetupTimeout == 0 {
		t.Errorf("defaults not applied: %+v", c)
	}
}

// --- fake environments backend for bootstrap tests ---

type bfCreateConfig struct {
	Image       string
	Labels      map[string]string
	NetworkMode output.NetworkMode
}

// bfRuntime maps workspace short names to environment IDs for bootstrap tests.
// workspace short names (from Labels["naoki.workspace"]) to the environment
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

func (f *bfRuntime) Create(_ context.Context, cfg bfCreateConfig) (string, error) {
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

func (f *bfRuntime) Exec(_ context.Context, envID string, cmd []string, _ string) (output.ExecResult, error) {
	f.mu.Lock()
	failID := f.wsToID[f.failCloneWS]
	f.mu.Unlock()

	// Fail clone for the designated workspace.
	if envID == failID && len(cmd) >= 2 && cmd[0] == "git" && cmd[1] == "clone" {
		return output.ExecResult{ExitCode: 1, Stderr: "simulated clone failure for " + f.failCloneWS}, nil
	}
	// git rev-parse HEAD → return a fixed SHA.
	if len(cmd) >= 2 && cmd[0] == "git" && cmd[len(cmd)-1] == "HEAD" {
		return output.ExecResult{ExitCode: 0, Stdout: "aabbccdd\n"}, nil
	}
	return output.ExecResult{ExitCode: 0}, nil
}

func (*bfRuntime) Logs(_ context.Context, _ string) (io.ReadCloser, io.ReadCloser, error) {
	return nil, nil, nil
}

type bfEnvironmentsProvider struct{ rt *bfRuntime }

func (p *bfEnvironmentsProvider) NewGroup() output.EnvironmentsGroup { return newBFGroup(p.rt) }
func (*bfEnvironmentsProvider) List(context.Context, map[string]string) ([]output.ListedEnvironment, error) {
	return nil, nil
}
func (*bfEnvironmentsProvider) Remove(context.Context, string) error { return nil }
func (*bfEnvironmentsProvider) PruneOrphanJobNetworks(context.Context) error {
	return nil
}
func (*bfEnvironmentsProvider) Close() error { return nil }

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
func (*bfProvider) GetPR(_ context.Context, _, _ string, _ int) (*vcs.PullRequest, error) {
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

type bfGroup struct {
	rt   *bfRuntime
	mu   sync.Mutex
	envs map[string]output.Environment
}

func newBFGroup(rt *bfRuntime) *bfGroup {
	return &bfGroup{rt: rt, envs: make(map[string]output.Environment)}
}

func (g *bfGroup) Boot(ctx context.Context, key string, cfg output.EnvironmentConfig) (output.Environment, error) {
	if cfg.Labels == nil {
		cfg.Labels = map[string]string{}
	}
	cfg.Labels["naoki.workspace"] = key
	ctr := environmentConfigToCreate(cfg)
	id, err := g.rt.Create(ctx, ctr)
	if err != nil {
		return nil, err
	}
	if err := g.rt.Start(ctx, id); err != nil {
		return nil, err
	}
	env := &bfEnv{rt: g.rt, id: id}
	g.mu.Lock()
	g.envs[key] = env
	g.mu.Unlock()
	return env, nil
}

func (g *bfGroup) Get(key string) (output.Environment, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	env, ok := g.envs[key]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	return env, nil
}

func (g *bfGroup) Environments() map[string]output.Environment {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make(map[string]output.Environment, len(g.envs))
	for k, v := range g.envs {
		out[k] = v
	}
	return out
}

func (g *bfGroup) Disconnect() error {
	g.mu.Lock()
	envs := make([]*bfEnv, 0, len(g.envs))
	for _, e := range g.envs {
		envs = append(envs, e.(*bfEnv))
	}
	g.envs = make(map[string]output.Environment)
	g.mu.Unlock()
	for _, e := range envs {
		_ = e.Disconnect()
	}
	return nil
}

type bfEnv struct {
	rt *bfRuntime
	id string
}

func (e *bfEnv) Name() string                     { return e.id }
func (e *bfEnv) Config() output.EnvironmentConfig { return output.EnvironmentConfig{} }
func (e *bfEnv) Status() output.EnvironmentStatus { return output.EnvironmentActive }
func (e *bfEnv) Exec(ctx context.Context, cmd []string, wd string) (output.ExecResult, error) {
	return e.rt.Exec(ctx, e.id, cmd, wd)
}
func (e *bfEnv) Disconnect() error {
	_ = e.rt.Stop(context.Background(), e.id, time.Second)
	return e.rt.Remove(context.Background(), e.id)
}

func environmentConfigToCreate(cfg output.EnvironmentConfig) bfCreateConfig {
	return bfCreateConfig{
		Image: cfg.Image, Labels: cfg.Labels, NetworkMode: cfg.NetworkMode,
	}
}

func testUseCase(rt *bfRuntime) *UseCase {
	return &UseCase{
		envProvider: &bfEnvironmentsProvider{rt: rt},
		broadcast:   broadcastutil.NoopBroadcast,
		shellUC:     posix_shell_steps.NewUseCase(),
		cfg:         Config{}.withDefaults(),
		log:         output.Discard,
	}
}

// --- tests ---

// TestBootstrapWorkspaces_FailedCloneClosesAll verifies that when one of
// three parallel bootstraps fails on clone, all three environments (the two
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

	group := u.envProvider.NewGroup()
	_, err := u.bootstrapEnvironments(
		context.Background(),
		Command{JobID: "job-1"},
		group, r, "naoki/exec/t-1/1",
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
		t.Errorf("Stop called %d times, want 3 (all environments)", nStopped)
	}
	if nRemoved != 3 {
		t.Errorf("Remove called %d times, want 3 (all environments)", nRemoved)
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

	group := u.envProvider.NewGroup()
	sessions, err := u.bootstrapEnvironments(
		context.Background(),
		Command{JobID: "job-1"},
		group, r, "naoki/exec/t-1/1",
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

	_ = group.Disconnect()
}

// --- seqRuntime for checkoutBranch tests ---

// seqEnv replays a fixed sequence of ExecResults for checkoutBranch tests.
type seqEnv struct {
	mu    sync.Mutex
	calls int
	resps []output.ExecResult
}

func (e *seqEnv) Name() string                     { return "seq" }
func (e *seqEnv) Config() output.EnvironmentConfig { return output.EnvironmentConfig{} }
func (e *seqEnv) Status() output.EnvironmentStatus { return output.EnvironmentActive }
func (e *seqEnv) Disconnect() error                { return nil }

func (e *seqEnv) Exec(_ context.Context, _ []string, _ string) (output.ExecResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	i := e.calls
	e.calls++
	if i < len(e.resps) {
		return e.resps[i], nil
	}
	return output.ExecResult{ExitCode: 0}, nil
}

// TestCheckoutBranch_FreshBranch verifies the happy path: `git checkout -b`
// succeeds on the first try with no fallback.
func TestCheckoutBranch_FreshBranch(t *testing.T) {
	env := &seqEnv{resps: []output.ExecResult{
		{ExitCode: 0}, // checkout -b succeeds
	}}
	u := &UseCase{}
	if err := u.checkoutBranch(context.Background(), env, "acme/repo", "naoki/exec/t-1/1"); err != nil {
		t.Fatalf("checkoutBranch: %v", err)
	}
	if env.calls != 1 {
		t.Errorf("Exec calls = %d, want 1 (no fallback needed)", env.calls)
	}
}

// TestCheckoutBranch_ExistingRemoteBranch verifies the fallback path: when
// `git checkout -b` fails (branch exists on remote from a prior aborted
// attempt), we fetch then check out from FETCH_HEAD — no error returned and
// exactly 3 Exec calls are made.
func TestCheckoutBranch_ExistingRemoteBranch(t *testing.T) {
	env := &seqEnv{resps: []output.ExecResult{
		{ExitCode: 128, Stderr: "fatal: A branch named 'naoki/exec/t-1/1' already exists"},
		{ExitCode: 0}, // fetch succeeds
		{ExitCode: 0}, // checkout -b FETCH_HEAD succeeds
	}}
	u := &UseCase{}
	if err := u.checkoutBranch(context.Background(), env, "acme/repo", "naoki/exec/t-1/1"); err != nil {
		t.Fatalf("checkoutBranch: %v", err)
	}
	if env.calls != 3 {
		t.Errorf("Exec calls = %d, want 3 (checkout -b, fetch, checkout from FETCH_HEAD)", env.calls)
	}
}

// TestCheckoutBranch_FetchFails verifies that if both the initial checkout
// and the fetch fail, the original checkout error is surfaced.
func TestCheckoutBranch_FetchFails(t *testing.T) {
	env := &seqEnv{resps: []output.ExecResult{
		{ExitCode: 128, Stderr: "branch exists"},
		{ExitCode: 1, Stderr: "no remote branch"},
	}}
	u := &UseCase{}
	err := u.checkoutBranch(context.Background(), env, "acme/repo", "naoki/exec/t-1/1")
	if err == nil {
		t.Fatal("expected error when both checkout and fetch fail")
	}
	if !strings.Contains(err.Error(), "checkout") {
		t.Errorf("error %q should mention checkout", err.Error())
	}
}
