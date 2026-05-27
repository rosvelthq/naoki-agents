package projects_test

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"testing"
	"time"

	"naokiagents/service/core/application/services/projects"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/projectenv"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// -- AggregateDeclared tests -------------------------------------------------

type fakeProjects struct {
	p *project.Project
}

func (f *fakeProjects) Create(context.Context, project.Project) (string, error) {
	return "", errors.New("not implemented")
}
func (f *fakeProjects) GetByID(_ context.Context, org, pid string) (*project.Project, error) {
	if f.p == nil {
		return nil, nil
	}
	return f.p, nil
}
func (f *fakeProjects) List(context.Context, string, int, int) ([]project.Summary, int, error) {
	return nil, 0, nil
}
func (f *fakeProjects) Delete(context.Context, string, string) error { return nil }
func (f *fakeProjects) UpsertDirectives(context.Context, []project.Directive) error {
	return nil
}
func (f *fakeProjects) ListDirectives(context.Context, string, *project.DirectiveKind, int, int) ([]project.Directive, int, error) {
	return nil, 0, nil
}
func (f *fakeProjects) RemoveDirective(context.Context, string, string) error { return nil }
func (f *fakeProjects) GetOrgIDByProjectID(_ context.Context, _ string) (string, error) {
	if f.p == nil {
		return "", nil
	}
	return f.p.OrganizationID, nil
}

type fakeLinks struct {
	rows []vcs.RepositoryLinkWithRepo
}

func (f *fakeLinks) Create(context.Context, vcs.RepositoryLink) (string, error) { return "", nil }
func (f *fakeLinks) ListByProject(context.Context, string) ([]vcs.RepositoryLink, error) {
	return nil, nil
}
func (f *fakeLinks) ListByProjectWithRepo(_ context.Context, _ string) ([]vcs.RepositoryLinkWithRepo, error) {
	return f.rows, nil
}
func (f *fakeLinks) GetByID(context.Context, string) (*vcs.RepositoryLink, error) {
	return nil, nil
}
func (f *fakeLinks) Remove(context.Context, string) error { return nil }
func (f *fakeLinks) ExistsByProjectAndRepository(context.Context, string, string) (bool, error) {
	return false, nil
}
func (f *fakeLinks) GetProjectIDByRepositoryID(context.Context, string) (string, error) {
	return "", nil
}

type fakeFiles struct {
	byRepo map[string]output.VirtualNaokifile
}

func (f *fakeFiles) GetByRepoID(_ context.Context, repoID string) (output.VirtualNaokifile, error) {
	v, ok := f.byRepo[repoID]
	if !ok {
		return output.VirtualNaokifile{}, output.ErrNaokifileNotFound
	}
	return v, nil
}
func (f *fakeFiles) Upsert(context.Context, string, []byte) (output.VirtualNaokifile, error) {
	return output.VirtualNaokifile{}, nil
}
func (f *fakeFiles) MarkSuperseded(context.Context, string) error { return nil }
func (f *fakeFiles) Delete(context.Context, string) error         { return nil }

type fakeParser struct {
	byBytes map[string]naokifile.Naokifile
}

func (f *fakeParser) Parse(_ context.Context, b []byte) (naokifile.ParseResult, error) {
	if n, ok := f.byBytes[string(b)]; ok {
		return naokifile.ParseResult{Naokifile: n, NormalizedBytes: b}, nil
	}
	return naokifile.ParseResult{}, errors.New("unknown content")
}
func (f *fakeParser) Marshal(naokifile.Naokifile) ([]byte, error) { return nil, nil }

type fakeEnvs struct {
	rows []projectenv.Env
}

func (f *fakeEnvs) ListByProject(context.Context, string) ([]projectenv.Env, error) {
	return f.rows, nil
}
func (f *fakeEnvs) Upsert(context.Context, projectenv.Env) error { return nil }
func (f *fakeEnvs) Delete(context.Context, string, string) error { return nil }

type declFakeVault struct {
	rows []projectenv.SecretMetadata
}

func (f *declFakeVault) ListMetadata(context.Context, string) ([]projectenv.SecretMetadata, error) {
	return f.rows, nil
}
func (f *declFakeVault) Resolve(context.Context, string, []string) (output.ResolveResult, error) {
	return output.ResolveResult{}, nil
}
func (f *declFakeVault) Put(context.Context, string, string, string, string) error { return nil }
func (f *declFakeVault) Delete(context.Context, string, string) error              { return nil }

func repoLink(repoID string) vcs.RepositoryLinkWithRepo {
	return vcs.RepositoryLinkWithRepo{
		Link:       vcs.RepositoryLink{ID: "l-" + repoID, RepositoryID: repoID, ProjectID: "p"},
		Repository: vcs.Repository{ID: repoID},
	}
}

func TestAggregateDeclared_AcrossRepos_AndComputesDiff(t *testing.T) {
	now := time.Now()
	repoA := repoLink("repo-a")
	repoB := repoLink("repo-b")

	nA := naokifile.Naokifile{Workflows: naokifile.Workflows{Runtime: naokifile.Runtime{
		Envs:    map[string]string{"DATABASE_URL": "${DATABASE_URL}", "NODE_ENV": "production"},
		Secrets: map[string]string{"GITHUB_TOKEN": "secret://naoki/github-token"},
	}}}
	nB := naokifile.Naokifile{Workflows: naokifile.Workflows{Runtime: naokifile.Runtime{
		Envs:    map[string]string{"DATABASE_URL": "${DATABASE_URL}", "PORT": "8080"},
		Secrets: map[string]string{"STRIPE_KEY": "secret://naoki/stripe"},
	}}}

	svc := projects.NewService(
		&fakeProjects{p: &project.Project{ID: "p", OrganizationID: "o"}},
		&fakeLinks{rows: []vcs.RepositoryLinkWithRepo{repoA, repoB}},
		&fakeFiles{byRepo: map[string]output.VirtualNaokifile{
			"repo-a": {RepoID: "repo-a", Content: []byte("A"), UpdatedAt: now},
			"repo-b": {RepoID: "repo-b", Content: []byte("B"), UpdatedAt: now},
		}},
		&fakeParser{byBytes: map[string]naokifile.Naokifile{"A": nA, "B": nB}},
		&fakeEnvs{rows: []projectenv.Env{{Name: "NODE_ENV", Value: "production"}}},
		&declFakeVault{rows: []projectenv.SecretMetadata{{Name: "GITHUB_TOKEN", Reference: "secret://naoki/github-token"}}},
	)

	resp, err := svc.AggregateDeclared(context.Background(), "o", "p")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	wantEnvNames := []string{"DATABASE_URL", "NODE_ENV", "PORT"}
	gotEnvNames := make([]string, len(resp.Envs))
	for i, e := range resp.Envs {
		gotEnvNames[i] = e.Name
	}
	if !reflect.DeepEqual(wantEnvNames, gotEnvNames) {
		t.Fatalf("env names = %v, want %v", gotEnvNames, wantEnvNames)
	}
	if got := resp.Envs[0].DeclaredBy; !reflect.DeepEqual(got, []string{"repo-a", "repo-b"}) {
		t.Fatalf("DATABASE_URL declared_by = %v", got)
	}
	if !reflect.DeepEqual(resp.MissingEnvs, []string{"DATABASE_URL", "PORT"}) {
		t.Fatalf("missing envs = %v", resp.MissingEnvs)
	}
	if !reflect.DeepEqual(resp.MissingSecrets, []string{"STRIPE_KEY"}) {
		t.Fatalf("missing secrets = %v", resp.MissingSecrets)
	}
	if !reflect.DeepEqual(resp.ConfiguredEnvs, []string{"NODE_ENV"}) {
		t.Fatalf("configured envs = %v", resp.ConfiguredEnvs)
	}
}

func TestAggregateDeclared_SkipsSupersededAndMissing(t *testing.T) {
	now := time.Now()
	supersededAt := now
	svc := projects.NewService(
		&fakeProjects{p: &project.Project{ID: "p", OrganizationID: "o"}},
		&fakeLinks{rows: []vcs.RepositoryLinkWithRepo{repoLink("repo-a"), repoLink("repo-b")}},
		&fakeFiles{byRepo: map[string]output.VirtualNaokifile{
			"repo-a": {RepoID: "repo-a", Content: []byte("A"), UpdatedAt: now, SupersededAt: &supersededAt},
		}},
		&fakeParser{byBytes: map[string]naokifile.Naokifile{
			"A": {Workflows: naokifile.Workflows{Runtime: naokifile.Runtime{Envs: map[string]string{"X": "1"}}}},
		}},
		&fakeEnvs{}, &declFakeVault{},
	)
	resp, err := svc.AggregateDeclared(context.Background(), "o", "p")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Envs) != 0 || len(resp.Secrets) != 0 {
		t.Fatalf("expected empty aggregation, got %+v", resp)
	}
}

func TestAggregateDeclared_ProjectNotFound(t *testing.T) {
	svc := projects.NewService(
		&fakeProjects{p: nil},
		&fakeLinks{}, &fakeFiles{}, &fakeParser{}, &fakeEnvs{}, &declFakeVault{},
	)
	if _, err := svc.AggregateDeclared(context.Background(), "o", "p"); err == nil {
		t.Fatal("expected error")
	}
}

// -- ResolveRuntime tests ----------------------------------------------------

type runtimeFakeVault struct {
	values  map[string]string
	missing []string
	err     error

	gotProjectID string
	gotRefs      []string
	calls        int
}

var _ output.ProjectSecretVault = (*runtimeFakeVault)(nil)

func (f *runtimeFakeVault) ListMetadata(context.Context, string) ([]projectenv.SecretMetadata, error) {
	return nil, nil
}

func (f *runtimeFakeVault) Resolve(_ context.Context, projectID string, refs []string) (output.ResolveResult, error) {
	f.calls++
	f.gotProjectID = projectID
	f.gotRefs = append([]string(nil), refs...)
	if f.err != nil {
		return output.ResolveResult{}, f.err
	}
	values := map[string]string{}
	for _, r := range refs {
		if v, ok := f.values[r]; ok {
			values[r] = v
		}
	}
	missing := append([]string(nil), f.missing...)
	if missing == nil {
		for _, r := range refs {
			if _, ok := f.values[r]; !ok {
				missing = append(missing, r)
			}
		}
	}
	sort.Strings(missing)
	return output.ResolveResult{Values: values, Missing: missing}, nil
}

func (f *runtimeFakeVault) Put(context.Context, string, string, string, string) error { return nil }
func (f *runtimeFakeVault) Delete(context.Context, string, string) error              { return nil }

func TestResolveRuntime_ProjectIDRequired(t *testing.T) {
	svc := projects.NewService(nil, nil, nil, nil, nil, &runtimeFakeVault{})
	_, err := svc.ResolveRuntime(context.Background(), projects.ResolveRuntimeInput{})
	if err == nil {
		t.Fatalf("expected error for empty project_id")
	}
}

func TestResolveRuntime_HappyPath(t *testing.T) {
	v := &runtimeFakeVault{values: map[string]string{
		"secret://naoki/github-token": "ghp_abc",
	}}
	svc := projects.NewService(nil, nil, nil, nil, nil, v)

	cmd := projects.ResolveRuntimeInput{
		ProjectID: "p-1",
		Image: naokifile.Image{
			Envs: map[string]string{"DOTNET_ROOT": "/usr/share/dotnet"},
		},
		Runtime: naokifile.Runtime{
			Envs: map[string]string{
				"NODE_ENV":  "production",
				"LOG_LEVEL": "${LOG_LEVEL:-info}",
				"PATH":      "${DOTNET_ROOT}:/usr/bin",
			},
			Secrets: map[string]string{
				"GITHUB_TOKEN": "secret://naoki/github-token",
			},
		},
	}
	resp, err := svc.ResolveRuntime(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.EnvValues["NODE_ENV"] != "production" {
		t.Errorf("NODE_ENV = %q", resp.EnvValues["NODE_ENV"])
	}
	if resp.EnvValues["LOG_LEVEL"] != "info" {
		t.Errorf("LOG_LEVEL = %q (want info via default)", resp.EnvValues["LOG_LEVEL"])
	}
	if resp.EnvValues["PATH"] != "/usr/share/dotnet:/usr/bin" {
		t.Errorf("PATH = %q", resp.EnvValues["PATH"])
	}
	if resp.SecretValues["GITHUB_TOKEN"] != "ghp_abc" {
		t.Errorf("GITHUB_TOKEN = %q", resp.SecretValues["GITHUB_TOKEN"])
	}
	if len(resp.UnboundEnvVars) != 0 || len(resp.UnresolvedRefs) != 0 {
		t.Errorf("expected no gaps, got unbound=%v unresolved=%v", resp.UnboundEnvVars, resp.UnresolvedRefs)
	}
	if v.gotProjectID != "p-1" {
		t.Errorf("vault projectID = %q", v.gotProjectID)
	}
}

func TestResolveRuntime_UnresolvedSecret(t *testing.T) {
	v := &runtimeFakeVault{missing: []string{"secret://naoki/github-token"}}
	svc := projects.NewService(nil, nil, nil, nil, nil, v)

	cmd := projects.ResolveRuntimeInput{
		ProjectID: "p-1",
		Runtime: naokifile.Runtime{
			Secrets: map[string]string{
				"GITHUB_TOKEN": "secret://naoki/github-token",
			},
		},
	}
	resp, err := svc.ResolveRuntime(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(resp.UnresolvedRefs, []string{"GITHUB_TOKEN"}) {
		t.Fatalf("UnresolvedRefs = %v", resp.UnresolvedRefs)
	}
	if len(resp.SecretValues) != 0 {
		t.Errorf("SecretValues should be empty, got %v", resp.SecretValues)
	}
}

func TestResolveRuntime_UnboundVarNoDefault(t *testing.T) {
	svc := projects.NewService(nil, nil, nil, nil, nil, &runtimeFakeVault{})
	cmd := projects.ResolveRuntimeInput{
		ProjectID: "p-1",
		Runtime: naokifile.Runtime{
			Envs: map[string]string{"GREETING": "hello, ${WHO}"},
		},
	}
	resp, err := svc.ResolveRuntime(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(resp.UnboundEnvVars, []string{"WHO"}) {
		t.Fatalf("UnboundEnvVars = %v", resp.UnboundEnvVars)
	}
	if resp.EnvValues["GREETING"] != "hello, " {
		t.Errorf("GREETING = %q (unbound should expand empty)", resp.EnvValues["GREETING"])
	}
}

func TestResolveRuntime_DefaultProvidesNoGap(t *testing.T) {
	svc := projects.NewService(nil, nil, nil, nil, nil, &runtimeFakeVault{})
	cmd := projects.ResolveRuntimeInput{
		ProjectID: "p-1",
		Runtime: naokifile.Runtime{
			Envs: map[string]string{"FOO": "${UNKNOWN:-fallback}"},
		},
	}
	resp, err := svc.ResolveRuntime(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.EnvValues["FOO"] != "fallback" {
		t.Errorf("FOO = %q", resp.EnvValues["FOO"])
	}
	if len(resp.UnboundEnvVars) != 0 {
		t.Errorf("expected no gaps, got %v", resp.UnboundEnvVars)
	}
}

func TestResolveRuntime_PerJobOverrideShadowsRuntimeEnv(t *testing.T) {
	svc := projects.NewService(nil, nil, nil, nil, nil, &runtimeFakeVault{})
	cmd := projects.ResolveRuntimeInput{
		ProjectID: "p-1",
		Runtime: naokifile.Runtime{
			Envs: map[string]string{"NODE_ENV": "production"},
		},
		PerJobOverrides: map[string]string{"NODE_ENV": "staging"},
	}
	resp, err := svc.ResolveRuntime(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.EnvValues["NODE_ENV"] != "staging" {
		t.Errorf("NODE_ENV = %q (want staging from per-job override)", resp.EnvValues["NODE_ENV"])
	}
}

func TestResolveRuntime_PerJobOverrideAppearsEvenWhenNotDeclared(t *testing.T) {
	svc := projects.NewService(nil, nil, nil, nil, nil, &runtimeFakeVault{})
	cmd := projects.ResolveRuntimeInput{
		ProjectID:       "p-1",
		PerJobOverrides: map[string]string{"DEBUG": "1"},
	}
	resp, err := svc.ResolveRuntime(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.EnvValues["DEBUG"] != "1" {
		t.Errorf("DEBUG = %q (per-job override missing from output)", resp.EnvValues["DEBUG"])
	}
}

func TestResolveRuntime_VaultErrorIsSurfaced(t *testing.T) {
	svc := projects.NewService(nil, nil, nil, nil, nil, &runtimeFakeVault{err: errors.New("boom")})
	cmd := projects.ResolveRuntimeInput{
		ProjectID: "p-1",
		Runtime: naokifile.Runtime{
			Secrets: map[string]string{"X": "secret://naoki/x"},
		},
	}
	_, err := svc.ResolveRuntime(context.Background(), cmd)
	if err == nil {
		t.Fatalf("expected error from vault, got nil")
	}
}

func TestResolveRuntime_DedupesSecretRefs(t *testing.T) {
	v := &runtimeFakeVault{values: map[string]string{"secret://naoki/foo": "v"}}
	svc := projects.NewService(nil, nil, nil, nil, nil, v)

	cmd := projects.ResolveRuntimeInput{
		ProjectID: "p-1",
		Runtime: naokifile.Runtime{
			Secrets: map[string]string{
				"A": "secret://naoki/foo",
				"B": "secret://naoki/foo",
			},
		},
	}
	resp, err := svc.ResolveRuntime(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(v.gotRefs) != 1 {
		t.Fatalf("expected vault to receive 1 deduped ref, got %v", v.gotRefs)
	}
	if resp.SecretValues["A"] != "v" || resp.SecretValues["B"] != "v" {
		t.Errorf("SecretValues = %v", resp.SecretValues)
	}
}

func TestResolveRuntime_OtherShellFormsPassThrough(t *testing.T) {
	svc := projects.NewService(nil, nil, nil, nil, nil, &runtimeFakeVault{})
	cmd := projects.ResolveRuntimeInput{
		ProjectID: "p-1",
		Runtime: naokifile.Runtime{
			Envs: map[string]string{
				"BARE":    "$VAR_no_braces",
				"FAIL":    "${VAR:?nope}",
				"CMD_SUB": "$(date)",
				"OPEN":    "${UNTERMINATED",
			},
		},
	}
	resp, err := svc.ResolveRuntime(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, name := range []string{"BARE", "FAIL", "CMD_SUB", "OPEN"} {
		if resp.EnvValues[name] != cmd.Runtime.Envs[name] {
			t.Errorf("%s passthrough failed: got %q want %q", name, resp.EnvValues[name], cmd.Runtime.Envs[name])
		}
	}
	if len(resp.UnboundEnvVars) != 0 {
		t.Errorf("non-${VAR} forms should not produce gaps, got %v", resp.UnboundEnvVars)
	}
}
