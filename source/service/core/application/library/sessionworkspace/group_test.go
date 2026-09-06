package sessionworkspace

import (
	"context"
	"testing"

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
func (f *fakeEnvRepo) Update(context.Context, domainenvironment.Environment) error { return nil }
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

type fakeProvider struct {
	lastID  string
	lastCmd []string
}

func (p *fakeProvider) NewGroup() output.EnvironmentsGroup { return nil }
func (p *fakeProvider) List(context.Context, map[string]string) ([]output.ListedEnvironment, error) {
	return nil, nil
}
func (p *fakeProvider) Remove(context.Context, string) error { return nil }
func (p *fakeProvider) ExecContainer(_ context.Context, id string, cmd []string, _ string) (output.ExecResult, error) {
	p.lastID = id
	p.lastCmd = cmd
	return output.ExecResult{ExitCode: 0, Stdout: "ok"}, nil
}
func (p *fakeProvider) CopyPath(context.Context, string, string, string) error { return nil }

func (p *fakeProvider) ContainerReachableAddr(context.Context, string, string, int) (string, error) {
	return "", nil
}
func (p *fakeProvider) PruneOrphanJobNetworks(context.Context) error { return nil }
func (p *fakeProvider) Close() error                                 { return nil }

func TestGroup_SnapshotRunningEndpoints(t *testing.T) {
	repo := &fakeEnvRepo{
		row: &domainenvironment.Environment{ID: "env-1", Status: domainenvironment.StatusRunning},
		endpoints: []domainenvironment.Endpoint{
			{ContainerName: "frontend", ContainerRef: "ctr-1", HostPort: 3000, ContainerPort: 3000},
			{ContainerName: "frontend", ContainerRef: "ctr-1", HostPort: 3001, ContainerPort: 3001},
		},
	}
	provider := &fakeProvider{}
	g := NewGroup("tkt-1", repo, provider)

	envs := g.Environments()
	if len(envs) != 1 {
		t.Fatalf("len=%d want 1", len(envs))
	}
	env, err := g.Get("frontend")
	if err != nil {
		t.Fatal(err)
	}
	res, err := env.Exec(context.Background(), []string{"echo", "hi"}, "/workspace")
	if err != nil {
		t.Fatal(err)
	}
	if res.Stdout != "ok" || provider.lastID != "ctr-1" {
		t.Fatalf("exec result=%+v lastID=%q", res, provider.lastID)
	}
}

func TestGroup_EmptyWhenNotRunning(t *testing.T) {
	repo := &fakeEnvRepo{
		row: &domainenvironment.Environment{ID: "env-1", Status: domainenvironment.StatusBooting},
	}
	g := NewGroup("tkt-1", repo, &fakeProvider{})
	if n := len(g.Environments()); n != 0 {
		t.Fatalf("len=%d want 0 while BOOTING", n)
	}
}

func TestGroup_AliasResolvesToPrimary(t *testing.T) {
	repo := &fakeEnvRepo{
		row: &domainenvironment.Environment{ID: "env-1", Status: domainenvironment.StatusRunning},
		endpoints: []domainenvironment.Endpoint{
			{ContainerName: "web", ContainerRef: "ctr-web", HostPort: 3000, ContainerPort: 3000},
		},
	}
	g := NewGroup("tkt-1", repo, &fakeProvider{})
	g.Alias("Landing-Page", "web")
	g.Alias("web", "web") // no-op

	envs := g.Environments()
	if _, ok := envs["web"]; !ok {
		t.Fatal("missing primary web")
	}
	if _, ok := envs["Landing-Page"]; !ok {
		t.Fatal("missing alias Landing-Page")
	}
	env, err := g.Get("Landing-Page")
	if err != nil {
		t.Fatal(err)
	}
	if env.Name() != "web" {
		t.Fatalf("Name()=%q want web", env.Name())
	}
}

