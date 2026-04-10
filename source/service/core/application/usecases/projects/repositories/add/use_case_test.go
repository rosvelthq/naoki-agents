package add_test

import (
	"context"
	"errors"
	"testing"

	addrepositories "naokiagents/service/core/application/usecases/projects/repositories/add"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/project"
)

func orgFound() *testutil.MockOrganizationRepository {
	return &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return &organization.Organization{ID: "org-1"}, nil
		},
	}
}

func projectFound() *testutil.MockProjectRepository {
	return &testutil.MockProjectRepository{
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1", Name: "my-project"}, nil
		},
		AddRepositoriesFn: func(_ context.Context, _ []project.Repository) error { return nil },
	}
}

func TestExecute_HappyPath(t *testing.T) {
	uc := addrepositories.NewUseCase(projectFound(), orgFound())

	resp, err := uc.Execute(context.Background(), addrepositories.Command{
		AccountID:   "a-1",
		ProjectName: "my-project",
		Repos: []addrepositories.RepoRef{
			{LocalPath: "/repo", Remote: ""},
			{LocalPath: "", Remote: "https://github.com/org/repo.git"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Repositories) != 2 {
		t.Fatalf("len(Repositories) = %d, want 2", len(resp.Repositories))
	}
	if resp.Repositories[0].LocalPath != "/repo" {
		t.Errorf("Repositories[0].LocalPath = %q, want %q", resp.Repositories[0].LocalPath, "/repo")
	}
	if resp.Repositories[1].Remote != "https://github.com/org/repo.git" {
		t.Errorf("Repositories[1].Remote = %q, want %q", resp.Repositories[1].Remote, "https://github.com/org/repo.git")
	}
}

func TestExecute_OrgLookupError(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return nil, errors.New("db connection lost")
		},
	}
	uc := addrepositories.NewUseCase(&testutil.MockProjectRepository{}, orgs)

	_, err := uc.Execute(context.Background(), addrepositories.Command{
		AccountID: "a-1", ProjectName: "my-project",
		Repos: []addrepositories.RepoRef{{LocalPath: "/repo"}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_OrgNotFound(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return nil, nil
		},
	}
	uc := addrepositories.NewUseCase(&testutil.MockProjectRepository{}, orgs)

	_, err := uc.Execute(context.Background(), addrepositories.Command{
		AccountID: "a-1", ProjectName: "my-project",
		Repos: []addrepositories.RepoRef{{LocalPath: "/repo"}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_GetByNameError(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return nil, errors.New("db error")
		},
	}
	uc := addrepositories.NewUseCase(projects, orgFound())

	_, err := uc.Execute(context.Background(), addrepositories.Command{
		AccountID: "a-1", ProjectName: "my-project",
		Repos: []addrepositories.RepoRef{{LocalPath: "/repo"}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ProjectNotFound(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return nil, nil
		},
	}
	uc := addrepositories.NewUseCase(projects, orgFound())

	_, err := uc.Execute(context.Background(), addrepositories.Command{
		AccountID: "a-1", ProjectName: "missing",
		Repos: []addrepositories.RepoRef{{LocalPath: "/repo"}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_AddFails(t *testing.T) {
	projects := projectFound()
	projects.AddRepositoriesFn = func(_ context.Context, _ []project.Repository) error {
		return errors.New("duplicate")
	}
	uc := addrepositories.NewUseCase(projects, orgFound())

	_, err := uc.Execute(context.Background(), addrepositories.Command{
		AccountID: "a-1", ProjectName: "my-project",
		Repos: []addrepositories.RepoRef{{LocalPath: "/repo"}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
