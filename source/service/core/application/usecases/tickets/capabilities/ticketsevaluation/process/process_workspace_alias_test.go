package process

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/application/library/sessionworkspace"
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/unit"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/process/library"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
)

// stubExec answers the one command this test's subject runs: git remote get-url
// origin. It used to be a full pod.Pod with a Status() hardcoded to ACTIVE and a
// Spec() nobody read.
type stubExec struct{ remote string }

func (s stubExec) Exec(_ context.Context, cmd []string, _ string) (unit.Result, error) {
	if strings.Contains(strings.Join(cmd, " "), "remote get-url origin") {
		return unit.Result{ExitCode: 0, Stdout: s.remote + "\n"}, nil
	}
	return unit.Result{ExitCode: 0}, nil
}

// ws is one attached workspace as this package models it.
func ws(name, ref, remote string) attachedWorkspace {
	return attachedWorkspace{name: name, ref: ecosystem.UnitRef(ref), exec: stubExec{remote: remote}}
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
func (f *aliasEnvRepo) Update(context.Context, domainenvironment.Environment) error     { return nil }
func (f *aliasEnvRepo) SetPhase(context.Context, string, domainenvironment.Phase) error { return nil }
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

// aliasSvc is the Ecosystems service: exec by ref, and a declaration. It answers
// the origin URL per ref, which is how faceKeyForRepo tells the units apart.
type aliasSvc struct {
	remotes map[string]string // unit ref → origin URL
}

func (d aliasSvc) Exec(_ context.Context, ref ecosystem.UnitRef, c ecosystem.Command) (ecosystem.ExecResult, error) {
	if strings.Contains(strings.Join(c.Argv, " "), "remote get-url origin") {
		return ecosystem.ExecResult{ExitCode: 0, Stdout: d.remotes[string(ref)] + "\n"}, nil
	}
	return ecosystem.ExecResult{ExitCode: 0}, nil
}

func (d aliasSvc) Declaration() ecosystem.Declaration {
	return ecosystem.Declaration{Driver: "alias"}
}

func TestAliasReposOntoFaces_AcmeFaces(t *testing.T) {
	t.Parallel()
	repos := []proclib.ResolvedRepo{
		{Owner: "acme-org", Name: "acme-supabase"},
		{Owner: "acme-org", Name: "acme-app"},
	}
	const (
		supabaseRemote = "https://github.com/acme-org/acme-supabase.git"
		appRemote      = "git@github.com:acme-org/acme-app.git"
	)
	// Three faces on one unit — api, studio, mail all live in ctr-supabase — which
	// is the shape acme-supabase's real NAOKIFILE declares.
	attached := map[string]attachedWorkspace{
		"api":    ws("api", "ctr-supabase", supabaseRemote),
		"studio": ws("studio", "ctr-supabase", supabaseRemote),
		"mail":   ws("mail", "ctr-supabase", supabaseRemote),
		"web":    ws("web", "ctr-app", appRemote),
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
	svc := aliasSvc{remotes: map[string]string{
		"ctr-supabase": supabaseRemote,
		"ctr-app":      appRemote,
	}}
	group := sessionworkspace.NewGroup("t-1", envs)
	if err := aliasReposOntoFaces(context.Background(), group, attached, repos); err != nil {
		t.Fatalf("aliasReposOntoFaces: %v", err)
	}
	resolved := resolveAll(agentlooptools.NewHost(svc, group), group)
	got, err := workspaceForRepo(resolved, repos[0])
	if err != nil {
		t.Fatalf("acme-supabase: %v", err)
	}
	if got.ref != "ctr-supabase" {
		t.Fatalf("acme-supabase ref=%q", got.ref)
	}
	got, err = workspaceForRepo(resolved, repos[1])
	if err != nil {
		t.Fatalf("acme-app: %v", err)
	}
	if got.ref != "ctr-app" {
		t.Fatalf("acme-app ref=%q", got.ref)
	}
}

func TestWorkspaceForRepo_UniqueContainerMultiFace(t *testing.T) {
	t.Parallel()
	// One unit, two faces: the repo must resolve through either.
	attached := map[string]attachedWorkspace{
		"api":    ws("api", "ctr-1", ""),
		"studio": ws("studio", "ctr-1", ""),
	}
	got, err := workspaceForRepo(attached, proclib.ResolvedRepo{Owner: "acme", Name: "backend"})
	if err != nil {
		t.Fatalf("unique container: %v", err)
	}
	if got.ref != "ctr-1" {
		t.Fatalf("ref=%q", got.ref)
	}
}
