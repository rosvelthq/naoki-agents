package sessionworkspace

import (
	"context"
	"sync"
	"testing"
	"time"

	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
)

type fakeEnvRepo struct {
	row       *domainenvironment.Environment
	endpoints []domainenvironment.Endpoint
}

func (f *fakeEnvRepo) Insert(context.Context, domainenvironment.Environment) (*domainenvironment.Environment, error) {
	return nil, nil
}
func (f *fakeEnvRepo) GetByID(context.Context, string) (*domainenvironment.Environment, error) {
	return nil, nil
}
func (f *fakeEnvRepo) GetActiveByTicketID(context.Context, string) (*domainenvironment.Environment, error) {
	return f.row, nil
}
func (f *fakeEnvRepo) List(context.Context, output.EnvironmentListFilter) ([]domainenvironment.Environment, int, error) {
	return nil, 0, nil
}
func (f *fakeEnvRepo) Update(context.Context, domainenvironment.Environment) error     { return nil }
func (f *fakeEnvRepo) SetPhase(context.Context, string, domainenvironment.Phase) error { return nil }
func (f *fakeEnvRepo) ReplaceEndpoints(context.Context, string, []domainenvironment.Endpoint) error {
	return nil
}
func (f *fakeEnvRepo) ListEndpointsByEnvironmentID(context.Context, string) ([]domainenvironment.Endpoint, error) {
	return f.endpoints, nil
}
func (f *fakeEnvRepo) GetEndpoint(context.Context, string, string, int) (*domainenvironment.Endpoint, error) {
	return nil, nil
}
func (f *fakeEnvRepo) DeleteEndpointsByEnvironmentID(context.Context, string) error { return nil }

func TestGroup_SnapshotRunningEndpoints(t *testing.T) {
	repo := &fakeEnvRepo{
		row: &domainenvironment.Environment{ID: "env-1", Status: domainenvironment.StatusRunning},
		endpoints: []domainenvironment.Endpoint{
			{ContainerName: "frontend", ContainerRef: "ctr-1", HostPort: 3000, ContainerPort: 3000},
			{ContainerName: "frontend", ContainerRef: "ctr-1", HostPort: 3001, ContainerPort: 3001},
		},
	}
	g := NewGroup("tkt-1", repo)

	// Two endpoints, one container: a workspace is a unit, not a port.
	if names := g.Names(); len(names) != 1 || names[0] != "frontend" {
		t.Fatalf("names=%v want [frontend]", names)
	}
	if g.EnvironmentID() != "env-1" {
		t.Fatalf("EnvironmentID()=%q want env-1", g.EnvironmentID())
	}
	ref, ok := g.Unit("frontend")
	if !ok || ref != "ctr-1" {
		t.Fatalf("Unit(frontend)=%q,%v want ctr-1,true", ref, ok)
	}
	if _, ok := g.Unit("nope"); ok {
		t.Fatal("resolved a workspace that is not in the environment")
	}
}

func TestGroup_ResolvesRunningEnvironmentWithApplicationError(t *testing.T) {
	repo := &fakeEnvRepo{
		row: &domainenvironment.Environment{
			ID: "env-1", Status: domainenvironment.StatusRunning,
			AppStatus: domainenvironment.AppStatusError, AppError: "setup failed",
		},
		endpoints: []domainenvironment.Endpoint{{ContainerName: "web", ContainerRef: "unit-web"}},
	}
	group := NewGroup("tkt-1", repo)
	if ref, ok := group.Unit("web"); !ok || ref != "unit-web" {
		t.Fatalf("Unit(web)=%q,%v", ref, ok)
	}
}

func TestGroup_EmptyWhenNotRunning(t *testing.T) {
	repo := &fakeEnvRepo{
		row: &domainenvironment.Environment{ID: "env-1", Status: domainenvironment.StatusBooting},
	}
	g := NewGroup("tkt-1", repo)
	if n := len(g.Names()); n != 0 {
		t.Fatalf("len=%d want 0 while BOOTING", n)
	}
	if id := g.EnvironmentID(); id != "" {
		t.Fatalf("EnvironmentID()=%q want empty while BOOTING", id)
	}
}

func TestGroup_IDWithoutPriorSnapshot(t *testing.T) {
	repo := &fakeEnvRepo{
		row: &domainenvironment.Environment{ID: "env-1", Status: domainenvironment.StatusRunning},
	}
	g := NewGroup("tkt-1", repo)
	if g.EnvironmentID() != "env-1" {
		t.Fatalf("EnvironmentID()=%q want env-1 without a prior resolve", g.EnvironmentID())
	}
}

func TestGroup_AliasResolvesToPrimary(t *testing.T) {
	repo := &fakeEnvRepo{
		row: &domainenvironment.Environment{ID: "env-1", Status: domainenvironment.StatusRunning},
		endpoints: []domainenvironment.Endpoint{
			{ContainerName: "web", ContainerRef: "ctr-web", HostPort: 3000, ContainerPort: 3000},
		},
	}
	g := NewGroup("tkt-1", repo)
	g.Alias("Landing-Page", "web")
	g.Alias("web", "web") // no-op

	primary, ok := g.Unit("web")
	if !ok {
		t.Fatal("missing primary web")
	}
	alias, ok := g.Unit("Landing-Page")
	if !ok {
		t.Fatal("missing alias Landing-Page")
	}
	// The old test asserted the alias resolved to a pod whose Key() was "web".
	// Asserting the refs are equal says the same thing and says it about the thing
	// that is actually addressed.
	if alias != primary {
		t.Fatalf("alias ref=%q primary ref=%q; an alias must name the same unit", alias, primary)
	}
}

// TestGroup_RereadsOnEveryCall is the behaviour the old implementation documented
// in a comment and no test held down: a workspace that appears mid-turn has to be
// visible to the tools that run after it.
func TestGroup_RereadsOnEveryCall(t *testing.T) {
	repo := &fakeEnvRepo{row: &domainenvironment.Environment{ID: "env-1", Status: domainenvironment.StatusRunning}}
	g := NewGroup("tkt-1", repo)
	if n := len(g.Names()); n != 0 {
		t.Fatalf("len=%d want 0 before anything is attached", n)
	}

	repo.endpoints = []domainenvironment.Endpoint{
		{ContainerName: "web", ContainerRef: "ctr-web", HostPort: 3000, ContainerPort: 3000},
	}
	if _, ok := g.Unit("web"); !ok {
		t.Fatal("a workspace attached after construction was not visible")
	}
}

type phasedEnvRepo struct {
	fakeEnvRepo
	mu    sync.Mutex
	reads int
}

func (f *phasedEnvRepo) GetActiveByTicketID(context.Context, string) (*domainenvironment.Environment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	row := *f.row
	if f.reads >= 3 {
		row.Phase = domainenvironment.PhaseInstalling
	}
	return &row, nil
}

// The environment is RUNNING before the clone finishes; a tool call must wait
// for the repository instead of acting on an empty workspace.
func TestGroup_UnitWaitsForClone(t *testing.T) {
	repo := &phasedEnvRepo{fakeEnvRepo: fakeEnvRepo{
		row: &domainenvironment.Environment{ID: "env-1", Status: domainenvironment.StatusRunning,
			AppStatus: domainenvironment.AppStatusStarting, Phase: domainenvironment.PhaseCloning},
		endpoints: []domainenvironment.Endpoint{{ContainerName: "web", ContainerRef: "ctr-1", HostPort: 5173, ContainerPort: 5173}},
	}}
	g := NewGroup("tkt-1", repo)
	g.cloneWait, g.clonePoll = time.Second, time.Millisecond
	ref, ok := g.Unit("web")
	if !ok || ref != "ctr-1" {
		t.Fatalf("Unit(web)=%q,%v want ctr-1,true", ref, ok)
	}
	repo.mu.Lock()
	defer repo.mu.Unlock()
	if repo.reads < 3 {
		t.Fatalf("reads=%d: Unit did not wait for the clone to finish", repo.reads)
	}
}

// A ready app never waits.
func TestGroup_UnitDoesNotWaitWhenReady(t *testing.T) {
	repo := &phasedEnvRepo{fakeEnvRepo: fakeEnvRepo{
		row: &domainenvironment.Environment{ID: "env-1", Status: domainenvironment.StatusRunning,
			AppStatus: domainenvironment.AppStatusReady, Phase: domainenvironment.PhaseCloning},
		endpoints: []domainenvironment.Endpoint{{ContainerName: "web", ContainerRef: "ctr-1"}},
	}}
	g := NewGroup("tkt-1", repo)
	g.cloneWait, g.clonePoll = time.Hour, time.Hour
	if _, ok := g.Unit("web"); !ok {
		t.Fatal("Unit(web) not resolved")
	}
}

// scriptedEnvRepo walks the environment through phases, one per read; the last
// phase repeats.
type scriptedEnvRepo struct {
	fakeEnvRepo
	mu     sync.Mutex
	phases []domainenvironment.Phase
	reads  int
}

func (f *scriptedEnvRepo) GetActiveByTicketID(context.Context, string) (*domainenvironment.Environment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	row := *f.row
	row.Phase = f.phases[min(f.reads, len(f.phases)-1)]
	f.reads++
	return &row, nil
}

// Commands wait out the install too, the way Codex and Cursor cloud agents only
// start once the setup script has run.
func TestGroup_WaitForSetupWaitsForInstall(t *testing.T) {
	repo := &scriptedEnvRepo{
		fakeEnvRepo: fakeEnvRepo{row: &domainenvironment.Environment{ID: "env-1", Status: domainenvironment.StatusRunning,
			AppStatus: domainenvironment.AppStatusStarting}},
		phases: []domainenvironment.Phase{domainenvironment.PhaseCloning, domainenvironment.PhaseInstalling,
			domainenvironment.PhaseInstalling, domainenvironment.PhaseBuilding},
	}
	g := NewGroup("tkt-1", repo)
	g.installWait, g.clonePoll = time.Second, time.Millisecond
	if _, still := g.WaitForSetup(context.Background()); still {
		t.Fatal("WaitForSetup gave up before the install finished")
	}
	if repo.reads != 4 {
		t.Fatalf("reads=%d want 4: stopped before the building phase", repo.reads)
	}
}

func TestGroup_WaitForSetupGivesUp(t *testing.T) {
	repo := &scriptedEnvRepo{
		fakeEnvRepo: fakeEnvRepo{row: &domainenvironment.Environment{ID: "env-1", Status: domainenvironment.StatusRunning,
			AppStatus: domainenvironment.AppStatusStarting}},
		phases: []domainenvironment.Phase{domainenvironment.PhaseInstalling},
	}
	g := NewGroup("tkt-1", repo)
	g.installWait, g.clonePoll = 20*time.Millisecond, time.Millisecond
	if _, still := g.WaitForSetup(context.Background()); !still {
		t.Fatal("WaitForSetup should report the install still running")
	}
}

// A failed install is not waited on: the app is no longer starting.
func TestGroup_WaitForSetupSkipsFailedInstall(t *testing.T) {
	repo := &scriptedEnvRepo{
		fakeEnvRepo: fakeEnvRepo{row: &domainenvironment.Environment{ID: "env-1", Status: domainenvironment.StatusRunning,
			AppStatus: domainenvironment.AppStatusError}},
		phases: []domainenvironment.Phase{domainenvironment.PhaseInstalling},
	}
	g := NewGroup("tkt-1", repo)
	g.installWait, g.clonePoll = time.Hour, time.Hour
	if waited, still := g.WaitForSetup(context.Background()); still || waited > time.Second {
		t.Fatalf("waited=%v still=%v on a failed install", waited, still)
	}
}
