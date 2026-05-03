package declared_requirements_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/projects/declared_requirements"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/projectenv"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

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
func (f *fakeEnvs) Upsert(context.Context, projectenv.Env) error      { return nil }
func (f *fakeEnvs) Delete(context.Context, string, string) error      { return nil }

type fakeVault struct {
	rows []projectenv.SecretMetadata
}

func (f *fakeVault) ListMetadata(context.Context, string) ([]projectenv.SecretMetadata, error) {
	return f.rows, nil
}
func (f *fakeVault) Resolve(context.Context, string, []string) (output.ResolveResult, error) {
	return output.ResolveResult{}, nil
}
func (f *fakeVault) Put(context.Context, string, string, string, string) error { return nil }
func (f *fakeVault) Delete(context.Context, string, string) error              { return nil }

func repoLink(repoID string) vcs.RepositoryLinkWithRepo {
	return vcs.RepositoryLinkWithRepo{
		Link:       vcs.RepositoryLink{ID: "l-" + repoID, RepositoryID: repoID, ProjectID: "p"},
		Repository: vcs.Repository{ID: repoID},
	}
}

func TestExecute_AggregatesAcrossRepos_AndComputesDiff(t *testing.T) {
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

	uc := declared_requirements.NewUseCase(
		&fakeProjects{p: &project.Project{ID: "p", OrganizationID: "o"}},
		&fakeLinks{rows: []vcs.RepositoryLinkWithRepo{repoA, repoB}},
		&fakeFiles{byRepo: map[string]output.VirtualNaokifile{
			"repo-a": {RepoID: "repo-a", Content: []byte("A"), UpdatedAt: now},
			"repo-b": {RepoID: "repo-b", Content: []byte("B"), UpdatedAt: now},
		}},
		&fakeParser{byBytes: map[string]naokifile.Naokifile{"A": nA, "B": nB}},
		&fakeEnvs{rows: []projectenv.Env{{Name: "NODE_ENV", Value: "production"}}},
		&fakeVault{rows: []projectenv.SecretMetadata{{Name: "GITHUB_TOKEN", Reference: "secret://naoki/github-token"}}},
	)

	resp, err := uc.Execute(context.Background(), declared_requirements.Command{OrganizationID: "o", ProjectID: "p"})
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
	// DATABASE_URL must be declared by both repos.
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

func TestExecute_SkipsSupersededAndMissing(t *testing.T) {
	now := time.Now()
	supersededAt := now
	uc := declared_requirements.NewUseCase(
		&fakeProjects{p: &project.Project{ID: "p", OrganizationID: "o"}},
		&fakeLinks{rows: []vcs.RepositoryLinkWithRepo{repoLink("repo-a"), repoLink("repo-b")}},
		&fakeFiles{byRepo: map[string]output.VirtualNaokifile{
			"repo-a": {RepoID: "repo-a", Content: []byte("A"), UpdatedAt: now, SupersededAt: &supersededAt},
			// repo-b deliberately absent → ErrNaokifileNotFound
		}},
		&fakeParser{byBytes: map[string]naokifile.Naokifile{
			"A": {Workflows: naokifile.Workflows{Runtime: naokifile.Runtime{Envs: map[string]string{"X": "1"}}}},
		}},
		&fakeEnvs{}, &fakeVault{},
	)
	resp, err := uc.Execute(context.Background(), declared_requirements.Command{OrganizationID: "o", ProjectID: "p"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Envs) != 0 || len(resp.Secrets) != 0 {
		t.Fatalf("expected empty aggregation, got %+v", resp)
	}
}

func TestExecute_ProjectNotFound(t *testing.T) {
	uc := declared_requirements.NewUseCase(
		&fakeProjects{p: nil},
		&fakeLinks{}, &fakeFiles{}, &fakeParser{}, &fakeEnvs{}, &fakeVault{},
	)
	if _, err := uc.Execute(context.Background(), declared_requirements.Command{OrganizationID: "o", ProjectID: "p"}); err == nil {
		t.Fatal("expected error")
	}
}
