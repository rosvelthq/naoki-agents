package process

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/application/library/sessionworkspace"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/process/library"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/core/ports/output/pod"
)

type stubPod struct {
	key, ref, remote string
}

func (s *stubPod) Key() string        { return s.key }
func (s *stubPod) Ref() string        { return s.ref }
func (s *stubPod) Spec() pod.Spec     { return pod.Spec{} }
func (s *stubPod) Status() pod.Status { return pod.StatusActive }
func (s *stubPod) Disconnect() error  { return nil }
func (s *stubPod) Exec(_ context.Context, cmd []string, _ string) (pod.ExecResult, error) {
	if strings.Contains(strings.Join(cmd, " "), "remote get-url origin") {
		return pod.ExecResult{ExitCode: 0, Stdout: s.remote + "\n"}, nil
	}
	return pod.ExecResult{ExitCode: 0}, nil
}

type aliasEnvRepo struct {
	row       *domainenvironment.Environment
	endpoints []domainenvironment.Endpoint
}

func (f *aliasEnvRepo) Insert(context.Context, domainenvironment.Environment) (*domainenvironment.Environment, error) {
	return nil, nil
}
func (f *aliasEnvRepo) GetByID(context.Context, string) (*domainenvironment.Environment, error) {
	return f.row, nil
}
func (f *aliasEnvRepo) GetActiveByTicketID(context.Context, string) (*domainenvironment.Environment, error) {
	return f.row, nil
}
func (f *aliasEnvRepo) List(context.Context, output.EnvironmentListFilter) ([]domainenvironment.Environment, int, error) {
	return nil, 0, nil
}
func (f *aliasEnvRepo) Update(context.Context, domainenvironment.Environment) error { return nil }
func (f *aliasEnvRepo) ReplaceEndpoints(context.Context, string, []domainenvironment.Endpoint) error {
	return nil
}
func (f *aliasEnvRepo) ListEndpointsByEnvironmentID(context.Context, string) ([]domainenvironment.Endpoint, error) {
	return f.endpoints, nil
}
func (f *aliasEnvRepo) GetEndpoint(context.Context, string, string, int) (*domainenvironment.Endpoint, error) {
	return nil, nil
}
func (f *aliasEnvRepo) DeleteEndpointsByEnvironmentID(context.Context, string) error { return nil }

type aliasPodDriver struct {
	remotes map[string]string // container ref → origin URL
}

func (d aliasPodDriver) NewEcosystem(pod.EcosystemID) pod.Ecosystem { return nil }
func (d aliasPodDriver) List(context.Context, map[string]string) ([]pod.Listed, error) {
	return nil, nil
}
func (d aliasPodDriver) Remove(context.Context, string) error { return nil }
func (d aliasPodDriver) Exec(_ context.Context, id string, cmd []string, _ string) (pod.ExecResult, error) {
	if strings.Contains(strings.Join(cmd, " "), "remote get-url origin") {
		return pod.ExecResult{ExitCode: 0, Stdout: d.remotes[id] + "\n"}, nil
	}
	return pod.ExecResult{ExitCode: 0}, nil
}
func (d aliasPodDriver) CopyPath(context.Context, string, string, string) error { return nil }
func (d aliasPodDriver) ReachableAddr(context.Context, string, pod.EcosystemID, int) (string, error) {
	return "", nil
}
func (d aliasPodDriver) PruneOrphanNets(context.Context) error { return nil }
func (d aliasPodDriver) Close() error                         { return nil }

func TestAliasReposOntoFaces_AcmeFaces(t *testing.T) {
	t.Parallel()
	repos := []proclib.ResolvedRepo{
		{Owner: "acme-org", Name: "acme-supabase"},
		{Owner: "acme-org", Name: "acme-app"},
	}
	api := &stubPod{key: "api", ref: "ctr-supabase", remote: "https://github.com/acme-org/acme-supabase.git"}
	web := &stubPod{key: "web", ref: "ctr-app", remote: "git@github.com:acme-org/acme-app.git"}
	attached := map[string]pod.Pod{
		"api":    api,
		"studio": &stubPod{key: "studio", ref: "ctr-supabase", remote: api.remote},
		"mail":   &stubPod{key: "mail", ref: "ctr-supabase", remote: api.remote},
		"web":    web,
	}
	if _, err := workspaceForRepo(attached, repos[0]); err == nil {
		t.Fatal("expected miss before aliases")
	}

	envs := &aliasEnvRepo{
		row: &domainenvironment.Environment{ID: "env-1", Status: domainenvironment.StatusRunning},
		endpoints: []domainenvironment.Endpoint{
			{ContainerName: "api", ContainerRef: "ctr-supabase"},
			{ContainerName: "studio", ContainerRef: "ctr-supabase"},
			{ContainerName: "mail", ContainerRef: "ctr-supabase"},
			{ContainerName: "web", ContainerRef: "ctr-app"},
		},
	}
	driver := aliasPodDriver{remotes: map[string]string{
		"ctr-supabase": "https://github.com/acme-org/acme-supabase.git",
		"ctr-app":      "git@github.com:acme-org/acme-app.git",
	}}
	group := sessionworkspace.NewGroup("t-1", envs, driver)
	if err := aliasReposOntoFaces(context.Background(), group, attached, repos); err != nil {
		t.Fatalf("aliasReposOntoFaces: %v", err)
	}
	resolved := group.Pods()
	got, err := workspaceForRepo(resolved, repos[0])
	if err != nil {
		t.Fatalf("acme-supabase: %v", err)
	}
	if got.Ref() != "ctr-supabase" {
		t.Fatalf("acme-supabase ref=%q", got.Ref())
	}
	got, err = workspaceForRepo(resolved, repos[1])
	if err != nil {
		t.Fatalf("acme-app: %v", err)
	}
	if got.Ref() != "ctr-app" {
		t.Fatalf("acme-app ref=%q", got.Ref())
	}
}

func TestWorkspaceForRepo_UniqueContainerMultiFace(t *testing.T) {
	t.Parallel()
	api := &stubPod{key: "api", ref: "ctr-1"}
	attached := map[string]pod.Pod{
		"api":    api,
		"studio": &stubPod{key: "studio", ref: "ctr-1"},
	}
	got, err := workspaceForRepo(attached, proclib.ResolvedRepo{Owner: "acme", Name: "backend"})
	if err != nil {
		t.Fatalf("unique container: %v", err)
	}
	if got.Ref() != "ctr-1" {
		t.Fatalf("ref=%q", got.Ref())
	}
}
