package projects_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/application/services/projects"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/integration"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/supabaseintegration"
	"naokiagents/service/core/domain/variable"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type fakeProjects struct {
	p *project.Project
}

func (f *fakeProjects) Create(context.Context, project.Project) (string, error) {
	return "", errors.New("not implemented")
}
func (f *fakeProjects) GetByID(_ context.Context, pid string) (*project.Project, error) {
	if f.p == nil {
		return nil, nil
	}
	return f.p, nil
}
func (f *fakeProjects) List(context.Context, int, int) ([]project.Summary, int, error) {
	return nil, 0, nil
}
func (f *fakeProjects) Update(context.Context, string, string) error { return nil }
func (f *fakeProjects) Delete(context.Context, string) error         { return nil }
func (f *fakeProjects) CountByOrganization(context.Context, string) (int64, error) {
	return 0, nil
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
func (f *fakeLinks) UpdateDefaultBranch(context.Context, string, string) error  { return nil }
func (f *fakeLinks) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }
func (f *fakeLinks) ListProjectIDsByRepositoryID(context.Context, string) ([]string, error) {
	return nil, nil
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
func (f *fakeFiles) EnsureUnconfigured(context.Context, string) error {
	return nil
}
func (f *fakeFiles) SetWorkspaceStatus(context.Context, string, naokifile.WorkspaceStatus, string, bool) error {
	return nil
}
func (f *fakeFiles) GetWorkspace(context.Context, string) (output.NaokifileWorkspace, error) {
	return output.NaokifileWorkspace{}, output.ErrNaokifileWorkspaceNotFound
}
func (f *fakeFiles) ListWorkspacesByRepoIDs(context.Context, []string) (map[string]output.NaokifileWorkspace, error) {
	return map[string]output.NaokifileWorkspace{}, nil
}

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

type fakeVars struct {
	byRepo map[string][]variable.Variable
	inject map[string]string
}

type fakePlanVars struct {
	*fakeVars
	plan variable.ResolutionPlan
}

func (f *fakePlanVars) ResolveVariablePlan(context.Context, string, string, variable.ValueTarget, string) (variable.ResolutionPlan, error) {
	return f.plan, nil
}

type fakeIntegrationResources struct{ resource integration.Resource }

func (f *fakeIntegrationResources) ListIntegrationResources(context.Context, string, string) ([]integration.Resource, error) {
	return []integration.Resource{f.resource}, nil
}
func (f *fakeIntegrationResources) GetIntegrationResourceBySlug(context.Context, string, string, string) (*integration.Resource, error) {
	return &f.resource, nil
}
func (f *fakeIntegrationResources) GetIntegrationResourceByID(context.Context, string, string, string) (*integration.Resource, error) {
	return &f.resource, nil
}

type fakeSupabaseIntegration struct {
	resolved interfaces.SupabaseResolvedOutput
}

func (f *fakeSupabaseIntegration) Discover(context.Context, string, string) ([]supabaseintegration.RemoteOrganization, []supabaseintegration.RemoteProject, error) {
	return nil, nil, nil
}
func (f *fakeSupabaseIntegration) EnsureTicketAssignments(context.Context, string, string, string) ([]supabaseintegration.Assignment, error) {
	return nil, nil
}
func (f *fakeSupabaseIntegration) ProvisionAssignment(context.Context, string, string) error {
	return nil
}
func (f *fakeSupabaseIntegration) ResolveOutput(context.Context, string, string, string, integration.Reference) (interfaces.SupabaseResolvedOutput, error) {
	return f.resolved, nil
}
func (f *fakeSupabaseIntegration) ListProjectLinks(context.Context, string, string) ([]supabaseintegration.ProjectLink, error) {
	return nil, nil
}
func (f *fakeSupabaseIntegration) PingConnection(context.Context, string, string) error { return nil }
func (f *fakeSupabaseIntegration) ApplyMigration(context.Context, string, string, string, string, string) error {
	return nil
}
func (f *fakeSupabaseIntegration) ListAppliedMigrations(context.Context, string, string, string) ([]supabaseintegration.AppliedMigration, error) {
	return nil, nil
}

func (f *fakeVars) ListByRepo(_ context.Context, _, repositoryID string) ([]variable.Variable, error) {
	return f.byRepo[repositoryID], nil
}
func (f *fakeVars) GetByName(context.Context, string, string, string, variable.ValueTarget) (*variable.Variable, error) {
	return nil, nil
}
func (f *fakeVars) Upsert(context.Context, variable.Variable, []variable.ValueTarget) error {
	return nil
}
func (f *fakeVars) Delete(context.Context, string, string, string, variable.ValueTarget) error {
	return nil
}
func (f *fakeVars) ResolveInjectMap(context.Context, string, string, variable.ValueTarget, string) (map[string]string, error) {
	if f.inject == nil {
		return map[string]string{}, nil
	}
	out := make(map[string]string, len(f.inject))
	for k, v := range f.inject {
		out[k] = v
	}
	return out, nil
}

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

	nA := naokifile.Naokifile{Workflows: naokifile.Workflows{Environment: naokifile.Environment{
		Variables: map[string]string{"DATABASE_URL": "${DATABASE_URL}", "NODE_ENV": "production"},
	}}}
	nB := naokifile.Naokifile{Workflows: naokifile.Workflows{Environment: naokifile.Environment{
		Variables: map[string]string{"DATABASE_URL": "${DATABASE_URL}", "PORT": "8080"},
	}}}

	svc := projects.NewService(
		&fakeProjects{p: &project.Project{ID: "p"}},
		&fakeLinks{rows: []vcs.RepositoryLinkWithRepo{repoA, repoB}},
		&fakeFiles{byRepo: map[string]output.VirtualNaokifile{
			"repo-a": {RepoID: "repo-a", Content: []byte("A"), UpdatedAt: now},
			"repo-b": {RepoID: "repo-b", Content: []byte("B"), UpdatedAt: now},
		}},
		&fakeParser{byBytes: map[string]naokifile.Naokifile{"A": nA, "B": nB}},
		&fakeVars{byRepo: map[string][]variable.Variable{
			"repo-a": {{Name: "NODE_ENV", Value: "production"}},
			"repo-b": {{Name: "GITHUB_TOKEN", Sensitive: true, Reference: "ref"}},
		}},
		nil,
	)

	resp, err := svc.AggregateDeclared(context.Background(), "o", "p", "")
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
	if !reflect.DeepEqual(resp.MissingEnvs, []string{"DATABASE_URL", "PORT"}) {
		t.Fatalf("missing envs = %v", resp.MissingEnvs)
	}
	if !reflect.DeepEqual(resp.ConfiguredEnvs, []string{"GITHUB_TOKEN", "NODE_ENV"}) {
		t.Fatalf("configured envs = %v", resp.ConfiguredEnvs)
	}
	if !reflect.DeepEqual(resp.ConfiguredSecrets, []string{"GITHUB_TOKEN"}) {
		t.Fatalf("configured secrets = %v", resp.ConfiguredSecrets)
	}
}

func TestAggregateDeclared_UnionsEnvExampleFromVCS(t *testing.T) {
	repoA := vcs.RepositoryLinkWithRepo{
		// DefaultBranch is on the link (DB truth); Repository may be empty
		// until ListByProjectWithRepo hydrates it — AggregateDeclared must
		// still fetch contracts using the link branch (+ ticket exec branch).
		Link: vcs.RepositoryLink{ID: "l-a", RepositoryID: "repo-a", ProjectID: "p", DefaultBranch: "main"},
		Repository: vcs.Repository{
			ID:              "repo-a",
			InstallationRID: "1",
			FullName:        "acme/api",
		},
	}
	nfContent := []byte("NF")
	var gotRef string
	var fetched []string
	prov := &testutil.MockVCSProvider{
		ListTreeFn: func(_ context.Context, _, _, ref, _ string, recursive bool) ([]vcs.TreeEntry, error) {
			gotRef = ref
			if !recursive {
				t.Fatal("expected recursive tree")
			}
			if ref == "main" {
				return []vcs.TreeEntry{
					{Path: ".naoki/NAOKIFILE", Type: "blob"},
					{Path: "README.md", Type: "blob"},
				}, nil
			}
			return []vcs.TreeEntry{
				{Path: ".env.example", Type: "blob"},
				{Path: "apps/web/.env", Type: "blob"},
				{Path: "apps/api/.env.example", Type: "blob"},
				{Path: ".naoki/NAOKIFILE", Type: "blob"},
			}, nil
		},
		GetFileContentFn: func(_ context.Context, _, _, ref, path string) ([]byte, error) {
			gotRef = ref
			fetched = append(fetched, ref+":"+path)
			switch path {
			case ".env.example":
				return []byte("# c\nAPI_KEY=\n"), nil
			case "apps/web/.env":
				return []byte("DATABASE_URL=\n"), nil
			case "apps/api/.env.example":
				return []byte("REDIS_URL=\n"), nil
			case ".naoki/NAOKIFILE":
				return nfContent, nil
			default:
				return nil, output.ErrFileNotFound
			}
		},
	}
	reg := &testutil.MockVCSProviderRegistry{
		ForInstallationFn: func(context.Context, string) (output.VCSProvider, error) {
			return prov, nil
		},
	}
	svc := projects.NewService(
		&fakeProjects{p: &project.Project{ID: "p"}},
		&fakeLinks{rows: []vcs.RepositoryLinkWithRepo{repoA}},
		&fakeFiles{byRepo: map[string]output.VirtualNaokifile{}},
		&fakeParser{byBytes: map[string]naokifile.Naokifile{
			string(nfContent): {Workflows: naokifile.Workflows{Environment: naokifile.Environment{
				Variables: map[string]string{"NODE_ENV": "production"},
			}}},
		}},
		&fakeVars{byRepo: map[string][]variable.Variable{
			"repo-a": {{Name: "NODE_ENV", Value: "production"}},
		}},
		reg,
	)

	ticketID := "019f637e-96f1-7c4b-a6b0-43059529f3e3"
	resp, err := svc.AggregateDeclared(context.Background(), "o", "p", ticketID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := make([]string, len(resp.Envs))
	for i, e := range resp.Envs {
		got[i] = e.Name
	}
	want := []string{"API_KEY", "DATABASE_URL", "NODE_ENV", "REDIS_URL"}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("env names = %v, want %v", got, want)
	}
	if !reflect.DeepEqual(resp.MissingEnvs, []string{"API_KEY", "DATABASE_URL", "REDIS_URL"}) {
		t.Fatalf("missing = %v", resp.MissingEnvs)
	}
	if gotRef == "" {
		t.Fatal("expected VCS calls")
	}
	wantFetched := []string{
		"main:.naoki/NAOKIFILE",
		"naoki/exec/" + ticketID + "/1:.env.example",
		"naoki/exec/" + ticketID + "/1:apps/api/.env.example",
		"naoki/exec/" + ticketID + "/1:apps/web/.env",
		"naoki/exec/" + ticketID + "/1:.naoki/NAOKIFILE",
	}
	if !reflect.DeepEqual(fetched, wantFetched) {
		t.Fatalf("fetched=%v want %v", fetched, wantFetched)
	}
}

func TestAggregateDeclared_ProjectNotFound(t *testing.T) {
	svc := projects.NewService(
		&fakeProjects{p: nil},
		&fakeLinks{}, &fakeFiles{}, &fakeParser{}, &fakeVars{}, nil,
	)
	if _, err := svc.AggregateDeclared(context.Background(), "o", "p", ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestResolveRuntime_ProjectIDRequired(t *testing.T) {
	svc := projects.NewService(nil, nil, nil, nil, &fakeVars{}, nil)
	_, err := svc.ResolveRuntime(context.Background(), interfaces.ResolveRuntimeInput{})
	if err == nil {
		t.Fatalf("expected error for empty project_id")
	}
}

func TestResolveRuntime_HappyPath_WithInject(t *testing.T) {
	svc := projects.NewService(nil, nil, nil, nil, &fakeVars{inject: map[string]string{
		"GITHUB_TOKEN": "ghp_abc",
		"DOTNET_ROOT":  "/usr/share/dotnet",
	}}, nil)

	cmd := interfaces.ResolveRuntimeInput{
		ProjectID:    "p-1",
		RepositoryID: "r-1",
		ImageEnv: naokifile.Environment{
			Variables: map[string]string{"DOTNET_ROOT": "/usr/share/dotnet"},
		},
		WorkflowsEnv: naokifile.Environment{
			Variables: map[string]string{
				"NODE_ENV":  "production",
				"VERBOSITY": "${LOG_LEVEL:-info}",
				"PATH":      "${DOTNET_ROOT}:/usr/bin",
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
	if resp.EnvValues["VERBOSITY"] != "info" {
		t.Errorf("VERBOSITY = %q", resp.EnvValues["VERBOSITY"])
	}
	if resp.EnvValues["PATH"] != "/usr/share/dotnet:/usr/bin" {
		t.Errorf("PATH = %q", resp.EnvValues["PATH"])
	}
	if resp.SecretValues["GITHUB_TOKEN"] != "ghp_abc" {
		t.Errorf("GITHUB_TOKEN = %q", resp.SecretValues["GITHUB_TOKEN"])
	}
}

func TestResolveRuntime_PerJobOverrideWins(t *testing.T) {
	svc := projects.NewService(nil, nil, nil, nil, &fakeVars{inject: map[string]string{"NODE_ENV": "production"}}, nil)
	resp, err := svc.ResolveRuntime(context.Background(), interfaces.ResolveRuntimeInput{
		ProjectID: "p-1", RepositoryID: "r-1",
		WorkflowsEnv:    naokifile.Environment{Variables: map[string]string{"NODE_ENV": "production"}},
		PerJobOverrides: map[string]string{"NODE_ENV": "staging", "DEBUG": "1"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.EnvValues["NODE_ENV"] != "staging" {
		t.Errorf("NODE_ENV = %q", resp.EnvValues["NODE_ENV"])
	}
	if resp.EnvValues["DEBUG"] != "1" {
		t.Errorf("DEBUG = %q", resp.EnvValues["DEBUG"])
	}
}

func TestResolveRuntime_IntegrationFallbackWithoutTicketDoesNotGate(t *testing.T) {
	ref := integration.Reference{ResourceID: "resource-1", ResourceSlug: "backend", Provider: integration.ProviderSupabase, OutputKey: "url"}
	vars := &fakePlanVars{fakeVars: &fakeVars{}, plan: variable.ResolutionPlan{Variables: []variable.Variable{{
		Name: "SUPABASE_URL", SourceKind: variable.SourceKindIntegrationTemplate,
		Value: "${int.backend.url:-http://localhost:54321}", IntegrationReferences: []integration.Reference{ref},
	}}}}
	base := projects.NewService(nil, nil, nil, nil, vars, nil)
	svc := projects.WithIntegrations(base,
		&fakeSupabaseIntegration{resolved: interfaces.SupabaseResolvedOutput{Warning: "ticket_scope_missing"}},
		&fakeIntegrationResources{resource: integration.Resource{ID: "resource-1", Slug: "backend", Provider: integration.ProviderSupabase}},
		currentorganization.New("org-1"),
	)
	resp, err := svc.ResolveRuntime(context.Background(), interfaces.ResolveRuntimeInput{ProjectID: "p-1", RepositoryID: "r-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.EnvValues["SUPABASE_URL"]; got != "http://localhost:54321" {
		t.Fatalf("SUPABASE_URL=%q", got)
	}
	if len(resp.IntegrationWarnings) != 1 || resp.IntegrationWarnings[0].Code != "ticket_scope_missing" {
		t.Fatalf("warnings=%+v", resp.IntegrationWarnings)
	}
	if len(resp.UnboundEnvVars) != 0 || len(resp.UnresolvedRefs) != 0 {
		t.Fatalf("integration warning must not gate: %+v", resp)
	}
}

func TestResolveRuntime_PlainIntegrationSugarMaterializes(t *testing.T) {
	ref := integration.Reference{ResourceID: "resource-1", ResourceSlug: "backend", Provider: integration.ProviderSupabase, OutputKey: "url"}
	vars := &fakePlanVars{fakeVars: &fakeVars{}, plan: variable.ResolutionPlan{Variables: []variable.Variable{{
		Name: "SUPABASE_URL", SourceKind: variable.SourceKindIntegrationTemplate,
		Value: "$int.backend.url", IntegrationReferences: []integration.Reference{ref},
	}}}}
	base := projects.NewService(nil, nil, nil, nil, vars, nil)
	svc := projects.WithIntegrations(base,
		&fakeSupabaseIntegration{resolved: interfaces.SupabaseResolvedOutput{Value: "https://ticket.supabase.co"}},
		&fakeIntegrationResources{resource: integration.Resource{ID: "resource-1", Slug: "backend", Provider: integration.ProviderSupabase}},
		currentorganization.New("org-1"),
	)
	resp, err := svc.ResolveRuntime(context.Background(), interfaces.ResolveRuntimeInput{ProjectID: "p-1", RepositoryID: "r-1", TicketID: "ticket-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.EnvValues["SUPABASE_URL"]; got != "https://ticket.supabase.co" {
		t.Fatalf("SUPABASE_URL=%q", got)
	}
}

func TestResolveRuntime_PlainIntegrationSugarWithoutTicketIsEmpty(t *testing.T) {
	ref := integration.Reference{ResourceID: "resource-1", ResourceSlug: "backend", Provider: integration.ProviderSupabase, OutputKey: "url"}
	vars := &fakePlanVars{fakeVars: &fakeVars{}, plan: variable.ResolutionPlan{Variables: []variable.Variable{{
		Name: "SUPABASE_URL", SourceKind: variable.SourceKindIntegrationTemplate,
		Value: "$int.backend.url", IntegrationReferences: []integration.Reference{ref},
	}}}}
	base := projects.NewService(nil, nil, nil, nil, vars, nil)
	svc := projects.WithIntegrations(base,
		&fakeSupabaseIntegration{resolved: interfaces.SupabaseResolvedOutput{Warning: "ticket_scope_missing"}},
		&fakeIntegrationResources{resource: integration.Resource{ID: "resource-1", Slug: "backend", Provider: integration.ProviderSupabase}},
		currentorganization.New("org-1"),
	)
	resp, err := svc.ResolveRuntime(context.Background(), interfaces.ResolveRuntimeInput{ProjectID: "p-1", RepositoryID: "r-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.EnvValues["SUPABASE_URL"]; got != "" {
		t.Fatalf("SUPABASE_URL=%q", got)
	}
	if len(resp.UnresolvedRefs) != 0 {
		t.Fatalf("without a ticket, empty integration output must not gate: %+v", resp.UnresolvedRefs)
	}
}

func TestResolveRuntime_EmptyTicketIntegrationOutputGates(t *testing.T) {
	ref := integration.Reference{ResourceID: "resource-1", ResourceSlug: "backend", Provider: integration.ProviderSupabase, OutputKey: "url"}
	vars := &fakePlanVars{fakeVars: &fakeVars{}, plan: variable.ResolutionPlan{Variables: []variable.Variable{{
		Name: "VITE_SUPABASE_URL", SourceKind: variable.SourceKindIntegrationTemplate,
		Value: "${int.backend.url}", IntegrationReferences: []integration.Reference{ref},
	}}}}
	base := projects.NewService(nil, nil, nil, nil, vars, nil)
	svc := projects.WithIntegrations(base,
		&fakeSupabaseIntegration{resolved: interfaces.SupabaseResolvedOutput{Warning: "assignment_not_ready"}},
		&fakeIntegrationResources{resource: integration.Resource{ID: "resource-1", Slug: "backend", Provider: integration.ProviderSupabase}},
		currentorganization.New("org-1"),
	)
	resp, err := svc.ResolveRuntime(context.Background(), interfaces.ResolveRuntimeInput{ProjectID: "p-1", RepositoryID: "r-1", TicketID: "ticket-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.EnvValues["VITE_SUPABASE_URL"]; got != "" {
		t.Fatalf("VITE_SUPABASE_URL=%q", got)
	}
	if len(resp.UnresolvedRefs) != 1 || resp.UnresolvedRefs[0] != "int.backend.url" {
		t.Fatalf("unresolved=%v", resp.UnresolvedRefs)
	}
}

func TestResolveRuntime_DirectScriptReferenceInjectsOnlyRequestedCanonicalSecret(t *testing.T) {
	vars := &fakePlanVars{fakeVars: &fakeVars{}}
	base := projects.NewService(nil, nil, nil, nil, vars, nil)
	svc := projects.WithIntegrations(base,
		&fakeSupabaseIntegration{resolved: interfaces.SupabaseResolvedOutput{Value: "branch-secret"}},
		&fakeIntegrationResources{resource: integration.Resource{ID: "resource-1", Slug: "backend", Provider: integration.ProviderSupabase}},
		currentorganization.New("org-1"),
	)
	resp, err := svc.ResolveRuntime(context.Background(), interfaces.ResolveRuntimeInput{
		ProjectID: "p-1", RepositoryID: "r-1", TicketID: "ticket-1",
		IntegrationTemplates: []string{"echo ${int.backend.secret-key}"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.SecretValues["INT__BACKEND__SECRET_KEY"]; got != "branch-secret" {
		t.Fatalf("secret canonical=%q", got)
	}
	if _, leaked := resp.EnvValues["INT__BACKEND__SECRET_KEY"]; leaked {
		t.Fatal("sensitive integration output must not be in public env values")
	}
}
