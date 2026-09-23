package process

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/services/dependencyanalyzer"
	resolveenv "naokiagents/service/core/application/services/projects"
	"naokiagents/service/core/application/usecases/testutil"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
	"naokiagents/service/core/application/usecases/workspace/capabilities/runtime/shellsteps"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/core/ports/output/pod"
	"naokiagents/services/ecosystem"
)

type bfRuntime struct {
	mu          sync.Mutex
	nextID      int
	wsToID      map[string]string
	stopped     []string
	removed     []string
	failCloneWS string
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

func (*bfRuntime) Start(_ context.Context, _ string) error { return nil }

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

func (f *bfRuntime) Exec(_ context.Context, envID string, cmd []string, _ string) (pod.ExecResult, error) {
	f.mu.Lock()
	failID := f.wsToID[f.failCloneWS]
	f.mu.Unlock()

	if envID == failID && len(cmd) >= 2 && cmd[0] == "git" && cmd[1] == "clone" {
		return pod.ExecResult{ExitCode: 1, Stderr: "simulated clone failure for " + f.failCloneWS}, nil
	}
	if len(cmd) >= 2 && cmd[0] == "git" && cmd[len(cmd)-1] == "HEAD" {
		return pod.ExecResult{ExitCode: 0, Stdout: "aabbccdd\n"}, nil
	}
	return pod.ExecResult{ExitCode: 0}, nil
}

func (*bfRuntime) Logs(_ context.Context, _ string) (io.ReadCloser, io.ReadCloser, error) {
	return nil, nil, nil
}

type bfCreateConfig struct {
	Image       string
	Labels      map[string]string
	NetworkMode pod.NetMode
}

// bfSvc is the Ecosystems service over the same in-memory runtime the old
// bfPodDriver drove. Provision creates one unit per spec and hands back its refs;
// Destroy stops and removes every unit it created, which is what this test asserts
// happens when one workspace's clone fails.
type bfSvc struct {
	rt    *bfRuntime
	mu    sync.Mutex
	units map[ecosystem.EcosystemRef][]string
}

func newBFSvc(rt *bfRuntime) *bfSvc {
	return &bfSvc{rt: rt, units: map[ecosystem.EcosystemRef][]string{}}
}

func (s *bfSvc) Provision(ctx context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
	out := ecosystem.Provisioned{Ref: ecosystem.EcosystemRef(spec.Name), Status: ecosystem.StatusActive}
	var created []string
	for _, u := range spec.Units {
		labels := map[string]string{"naoki.workspace": u.Name}
		for k, v := range u.Labels {
			labels[k] = v
		}
		id, err := s.rt.Create(ctx, bfCreateConfig{Image: u.Image, Labels: labels, NetworkMode: pod.NetMode(u.Net)})
		if err != nil {
			return ecosystem.Provisioned{}, err
		}
		if err := s.rt.Start(ctx, id); err != nil {
			return ecosystem.Provisioned{}, err
		}
		created = append(created, id)
		out.Units = append(out.Units, ecosystem.ProvisionedUnit{
			Name: u.Name, Ref: ecosystem.UnitRef(id), Status: ecosystem.StatusActive,
		})
	}
	s.mu.Lock()
	s.units[out.Ref] = created
	s.mu.Unlock()
	return out, nil
}

func (s *bfSvc) Exec(ctx context.Context, ref ecosystem.UnitRef, c ecosystem.Command) (ecosystem.ExecResult, error) {
	res, err := s.rt.Exec(ctx, string(ref), c.Argv, c.WorkDir)
	return res, err
}

func (s *bfSvc) Destroy(ctx context.Context, ref ecosystem.EcosystemRef) error {
	s.mu.Lock()
	ids := s.units[ref]
	delete(s.units, ref)
	s.mu.Unlock()
	for _, id := range ids {
		_ = s.rt.Stop(ctx, id, 0)
		_ = s.rt.Remove(ctx, id)
	}
	return nil
}

func (s *bfSvc) Declaration() ecosystem.Declaration {
	// Labels are declared because the runtime keys its workspaces by
	// naoki.workspace, which is how the clone-failure case finds the right unit.
	return ecosystem.Declaration{
		Driver:       "bf",
		Capabilities: []ecosystem.Capability{ecosystem.CapBridgeNet, ecosystem.CapLabels},
	}
}

type bfProvider struct{}

func (*bfProvider) InstallationCloneURL(_ context.Context, owner, repo string) (string, error) {
	return "https://example.com/" + owner + "/" + repo + ".git", nil
}
func (*bfProvider) GetDefaultBranch(_ context.Context, _, _ string) (string, error) { panic("unused") }
func (*bfProvider) CreateBranch(_ context.Context, _, _, _, _ string) error         { panic("unused") }
func (*bfProvider) DeleteBranch(_ context.Context, _, _, _ string) error            { panic("unused") }
func (*bfProvider) CompareBranches(context.Context, string, string, string, string) (int, int, error) {
	return 0, 0, nil
}
func (*bfProvider) GetLatestCommit(_ context.Context, _, _, _ string) (*vcs.Commit, error) {
	panic("unused")
}
func (*bfProvider) CreatePR(_ context.Context, _, _ string, in vcs.CreatePRInput) (*vcs.PullRequest, error) {
	return &vcs.PullRequest{
		Number: 1, HTMLURL: "https://github.com/acme/app/pull/1",
		HeadBranch: in.HeadBranch, BaseBranch: in.BaseBranch, Title: in.Title, State: vcs.PRStateOpen,
	}, nil
}
func (*bfProvider) UpdatePR(_ context.Context, _, _ string, _ int, _ vcs.UpdatePRInput) error {
	return nil
}
func (*bfProvider) MergePR(_ context.Context, _, _ string, _ int, _ vcs.MergeMethod) error {
	panic("unused")
}
func (*bfProvider) ClosePR(_ context.Context, _, _ string, _ int) error { panic("unused") }
func (*bfProvider) ListOpenPullRequests(_ context.Context, _, _ string, _ output.ListOpenPROpts) ([]vcs.PullRequest, error) {
	return nil, nil
}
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
func (*bfProvider) ArchiveURLAt(context.Context, string, string, string) (string, error) {
	return "", nil
}

func (*bfProvider) CreateRepository(_ context.Context, _ string, _ vcs.CreateRepoInput) (*vcs.CreatedRepo, error) {
	panic("unused")
}
func (*bfProvider) GetPR(_ context.Context, _, _ string, _ int) (*vcs.PullRequest, error) {
	panic("unused")
}

type bfGroup struct {
	rt   *bfRuntime
	mu   sync.Mutex
	envs map[string]pod.Pod
}

func newBFGroup(rt *bfRuntime) *bfGroup {
	return &bfGroup{rt: rt, envs: make(map[string]pod.Pod)}
}

func (g *bfGroup) ID() pod.EcosystemID { return "" }

func (g *bfGroup) Boot(ctx context.Context, key string, cfg pod.Spec) (pod.Pod, error) {
	if cfg.Labels == nil {
		cfg.Labels = map[string]string{}
	}
	cfg.Labels["naoki.workspace"] = key
	id, err := g.rt.Create(ctx, bfCreateConfig{Image: cfg.Image, Labels: cfg.Labels, NetworkMode: cfg.NetMode})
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

func (g *bfGroup) Get(key string) (pod.Pod, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	env, ok := g.envs[key]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	return env, nil
}

func (g *bfGroup) Pods() map[string]pod.Pod {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make(map[string]pod.Pod, len(g.envs))
	for k, v := range g.envs {
		out[k] = v
	}
	return out
}

func (g *bfGroup) Release(key string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.envs, key)
	return nil
}

func (g *bfGroup) Disconnect() error {
	g.mu.Lock()
	envs := make([]*bfEnv, 0, len(g.envs))
	for _, e := range g.envs {
		envs = append(envs, e.(*bfEnv))
	}
	g.envs = make(map[string]pod.Pod)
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

func (e *bfEnv) Key() string        { return e.id }
func (e *bfEnv) Ref() string        { return e.id }
func (e *bfEnv) Spec() pod.Spec     { return pod.Spec{} }
func (e *bfEnv) Status() pod.Status { return pod.StatusActive }
func (e *bfEnv) Exec(ctx context.Context, cmd []string, wd string) (pod.ExecResult, error) {
	return e.rt.Exec(ctx, e.id, cmd, wd)
}
func (e *bfEnv) Disconnect() error {
	_ = e.rt.Stop(context.Background(), e.id, time.Second)
	return e.rt.Remove(context.Background(), e.id)
}

func testBootstrapUseCase(t *testing.T, rt *bfRuntime) *UseCase {
	t.Helper()
	return &UseCase{
		ecosystems: newBFSvc(rt),
		broadcast:  broadcastutil.NoopBroadcast,
		shellUC:    shellsteps.NewUseCase(),
		log:        output.Discard,
	}
}

func testWorkspace(owner, name string) proclib.Workspace {
	return proclib.Workspace{
		Repo:            vcs.Repository{ID: name + "-id", FullName: owner + "/" + name},
		Owner:           owner,
		Name:            name,
		ShortName:       name,
		Branch:          "main",
		Provider:        &bfProvider{},
		InstallationRID: "inst-1",
		Build:           &repoimagebuild.Build{Status: repoimagebuild.StatusSucceeded, Digest: "sha256:test"},
		Naoki:           naokifile.Naokifile{},
		Env:             &resolveenv.ResolvedRuntime{},
	}
}

func TestBootstrapWorkspaces_FailedCloneClosesAll(t *testing.T) {
	rt := &bfRuntime{failCloneWS: "repo-b"}
	u := testBootstrapUseCase(t, rt)

	r := &proclib.Resolved{
		Ticket: &ticket.Ticket{ID: "t-1"},
		Workspaces: []proclib.Workspace{
			testWorkspace("acme", "repo-a"),
			testWorkspace("acme", "repo-b"),
			testWorkspace("acme", "repo-c"),
		},
	}

	_, _, _, err := u.bootstrapWorkspaces(context.Background(), "job-1", "t-1", r, "naoki/exec/t-1/1")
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
		t.Errorf("Stop called %d times, want 3", nStopped)
	}
	if nRemoved != 3 {
		t.Errorf("Remove called %d times, want 3", nRemoved)
	}
}

func TestBootstrapWorkspaces_AllSucceed(t *testing.T) {
	rt := &bfRuntime{}
	u := testBootstrapUseCase(t, rt)

	r := &proclib.Resolved{
		Ticket: &ticket.Ticket{ID: "t-1"},
		Workspaces: []proclib.Workspace{
			testWorkspace("acme", "repo-a"),
			testWorkspace("acme", "repo-b"),
			testWorkspace("acme", "repo-c"),
		},
	}

	sessions, _, release, err := u.bootstrapWorkspaces(context.Background(), "job-1", "t-1", r, "naoki/exec/t-1/1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(sessions) != 3 {
		t.Errorf("got %d sessions, want 3", len(sessions))
	}
	for _, s := range sessions {
		if s.BaseSHA != "aabbccdd" {
			t.Errorf("session %s baseSHA = %q, want aabbccdd", s.Env.ShortName, s.BaseSHA)
		}
	}

	rt.mu.Lock()
	nStopped := len(rt.stopped)
	rt.mu.Unlock()
	if nStopped != 0 {
		t.Errorf("Stop called %d times on success, want 0", nStopped)
	}

	// The cleanup the bootstrap returned, which for a legacy boot tears the
	// workspaces down. It used to be group.Disconnect() through an interface that
	// made a preview's no-op look like the same call.
	release()
}

type mockDependencyAnalyzer struct {
	prefBlocker *dependencyanalyzer.DetectedBlocker
	prefErr     error
}

func (m mockDependencyAnalyzer) AnalyzeDependencies(context.Context, string) (dependencyanalyzer.AnalyzeResult, error) {
	return dependencyanalyzer.AnalyzeResult{}, nil
}
func (m mockDependencyAnalyzer) ApplyBlocker(context.Context, string, dependencyanalyzer.DetectedBlocker) error {
	return nil
}
func (m mockDependencyAnalyzer) ApplySuggestions(context.Context, string, string, []dependencyanalyzer.DetectedBlocker) error {
	return nil
}
func (m mockDependencyAnalyzer) BeforeMoveToInProgress(context.Context, string) error {
	return nil
}
func (m mockDependencyAnalyzer) WireOnStart(context.Context, string, string) error {
	return nil
}
func (m mockDependencyAnalyzer) PreflightCheck(_ context.Context, _, _ string) (*dependencyanalyzer.DetectedBlocker, error) {
	return m.prefBlocker, m.prefErr
}
func (m mockDependencyAnalyzer) PostPublishCheck(context.Context, string, string, []string) (*dependencyanalyzer.DetectedBlocker, error) {
	return nil, nil
}

func TestPreflight_InteractiveTicketReturnsGate(t *testing.T) {
	u := &UseCase{
		tickets: &testutil.MockTicketRepository{
			GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
				return &ticket.Ticket{
					ID:              id,
					TicketTrackerID: "tracker-1",
					Kind:            ticket.KindInteractive,
					Status:          ticket.StatusInProgress,
				}, nil
			},
		},
		trackers: &testutil.MockTicketTrackerRepository{
			GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
				return &tickettracker.TicketTracker{ID: "tracker-1", ProjectID: "proj-1", OrganizationID: "org-1"}, nil
			},
		},
		links: &testutil.MockVCSRepositoryLinkRepository{
			ListByProjectWithRepoFn: func(_ context.Context, _ string) ([]vcs.RepositoryLinkWithRepo, error) {
				return []vcs.RepositoryLinkWithRepo{{Link: vcs.RepositoryLink{ID: "link-1"}}}, nil
			},
		},
		broadcast: broadcastutil.NoopBroadcast,
	}
	_, gate, err := u.preflight(context.Background(), "job-1", "t-1")
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if gate == nil {
		t.Fatal("expected gate for interactive ticket")
	}
	if gate.Reason != ticketexecution.StoppedReasonSetupFailed {
		t.Fatalf("reason = %q, want SETUP_FAILED", gate.Reason)
	}
}

func TestCheckDependencyPreflight_ReturnsGateWhenBlocked(t *testing.T) {
	u := &UseCase{deps: mockDependencyAnalyzer{prefBlocker: &dependencyanalyzer.DetectedBlocker{
		BlockerTicketID: "peer-1",
		Reason:          "file overlap 40%",
		Confidence:      0.8,
	}}}
	gate := u.checkDependencyPreflight(context.Background(), "job-1", "t-1")
	if gate == nil {
		t.Fatal("expected gate")
	}
	if gate.Reason != ticketexecution.StoppedReasonBlockedDependency {
		t.Fatalf("reason = %q, want blocked_dependency", gate.Reason)
	}
	if gate.Note == "" {
		t.Fatal("expected note")
	}
}

func TestCheckDependencyPreflight_NilWhenClear(t *testing.T) {
	u := &UseCase{deps: mockDependencyAnalyzer{}}
	if gate := u.checkDependencyPreflight(context.Background(), "", "t-1"); gate != nil {
		t.Fatalf("gate = %+v, want nil", gate)
	}
}

func TestCheckDependencyPreflight_NilWhenDepsUnset(t *testing.T) {
	u := &UseCase{}
	if gate := u.checkDependencyPreflight(context.Background(), "", "t-1"); gate != nil {
		t.Fatalf("gate = %+v, want nil", gate)
	}
}

func TestGateResponse_BlockedDependencyAttempt(t *testing.T) {
	u := &UseCase{}
	gate := proclib.GateBlockedDependency("peer-1", "overlap")
	resp := u.gateResponse(Command{JobID: "job-1", TicketID: "t-1"}, &proclib.Resolved{
		Ticket: &ticket.Ticket{ID: "t-1"},
	}, gate)
	if resp.Attempt.StoppedReason != ticketexecution.StoppedReasonBlockedDependency {
		t.Fatalf("stopped reason = %q", resp.Attempt.StoppedReason)
	}
	if resp.Attempt.Status != ticketexecution.StatusFailed {
		t.Fatalf("status = %q, want FAILED", resp.Attempt.Status)
	}
}

// TestExecutionUnitDropsWorkingDirWhenTheDriverCannotCarryIt: WorkingDir travels
// with Command under one capability, and this path sets a WorkingDir even though it
// sets no Command. A driver that honours neither must be asked for neither.
func TestExecutionUnitDropsWorkingDirWhenTheDriverCannotCarryIt(t *testing.T) {
	u := &UseCase{}
	ws := testWorkspace("acme", "repo-a")

	with := u.executionUnitFor("job-1", "t-1", ws, "branch", ecosystem.Declaration{
		Driver: "d", Capabilities: []ecosystem.Capability{ecosystem.CapBootCommand},
	})
	if with.WorkingDir == "" {
		t.Error("a driver that declares boot-command was not given a working dir")
	}

	without := u.executionUnitFor("job-1", "t-1", ws, "branch", ecosystem.Declaration{Driver: "d"})
	if without.WorkingDir != "" {
		t.Errorf("WorkingDir = %q; the driver cannot carry it", without.WorkingDir)
	}
}

// TestExecutionUnitDropsLabelsWhenTheDriverHasNowhereForThem is the other gate on
// the same function.
func TestExecutionUnitDropsLabelsWhenTheDriverHasNowhereForThem(t *testing.T) {
	u := &UseCase{}
	ws := testWorkspace("acme", "repo-a")

	with := u.executionUnitFor("job-1", "t-1", ws, "branch", ecosystem.Declaration{
		Driver: "d", Capabilities: []ecosystem.Capability{ecosystem.CapLabels},
	})
	if with.Labels["naoki.repo_key"] != "acme/repo-a" {
		t.Errorf("labels = %v, want the repo key", with.Labels)
	}

	without := u.executionUnitFor("job-1", "t-1", ws, "branch", ecosystem.Declaration{Driver: "d"})
	if len(without.Labels) != 0 {
		t.Errorf("labels = %v; the driver has nowhere to put them", without.Labels)
	}
}

// TestBootstrapRefusesAProvisionMissingAUnit: an ecosystem that comes back without
// a unit the spec asked for is the empty success this contract refuses, and it must
// not leave the rest running either.
func TestBootstrapRefusesAProvisionMissingAUnit(t *testing.T) {
	rt := &bfRuntime{}
	svc := &bfSvcMissingUnit{bfSvc: newBFSvc(rt), skip: "repo-b"}
	u := &UseCase{ecosystems: svc, broadcast: broadcastutil.NoopBroadcast, shellUC: shellsteps.NewUseCase(), log: output.Discard}

	r := &proclib.Resolved{
		Ticket: &ticket.Ticket{ID: "t-1"},
		Workspaces: []proclib.Workspace{
			testWorkspace("acme", "repo-a"),
			testWorkspace("acme", "repo-b"),
		},
	}
	_, _, _, err := u.bootstrapWorkspaces(context.Background(), "job-1", "t-1", r, "naoki/exec/t-1/1")
	if err == nil {
		t.Fatal("a provision that skipped a unit was accepted")
	}
	if !strings.Contains(err.Error(), "repo-b") {
		t.Errorf("error = %v, want it to name the missing unit", err)
	}
	rt.mu.Lock()
	removed := len(rt.removed)
	rt.mu.Unlock()
	if removed == 0 {
		t.Error("the units that did come up were left running")
	}
}

// bfSvcMissingUnit provisions everything and then forgets to report one unit, which
// is the shape of a driver that half-succeeded and said nothing.
type bfSvcMissingUnit struct {
	*bfSvc
	skip string
}

func (s *bfSvcMissingUnit) Provision(ctx context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
	out, err := s.bfSvc.Provision(ctx, spec)
	if err != nil {
		return out, err
	}
	kept := make([]ecosystem.ProvisionedUnit, 0, len(out.Units))
	for _, u := range out.Units {
		if u.Name == s.skip {
			continue
		}
		kept = append(kept, u)
	}
	out.Units = kept
	return out, nil
}

// TestBootstrapCarriesFaceAndRefOntoEachSession: the prompt's workspace catalog
// reads Session.Face, and Face used to come from the pod handle's Key(). An
// executor knows neither its name nor its ref, so both have to be carried
// explicitly — and leaving them empty would have emptied the catalog in silence.
func TestBootstrapCarriesFaceAndRefOntoEachSession(t *testing.T) {
	rt := &bfRuntime{}
	u := &UseCase{ecosystems: newBFSvc(rt), broadcast: broadcastutil.NoopBroadcast, shellUC: shellsteps.NewUseCase(), log: output.Discard}

	r := &proclib.Resolved{
		Ticket:     &ticket.Ticket{ID: "t-1"},
		Workspaces: []proclib.Workspace{testWorkspace("acme", "repo-a")},
	}
	sessions, _, release, err := u.bootstrapWorkspaces(context.Background(), "job-1", "t-1", r, "naoki/exec/t-1/1")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if len(sessions) != 1 {
		t.Fatalf("got %d sessions", len(sessions))
	}
	if sessions[0].Face != "repo-a" {
		t.Errorf("Face = %q, want repo-a", sessions[0].Face)
	}
	if sessions[0].Ref == "" {
		t.Error("Ref is empty; nothing downstream can address the unit")
	}
}
