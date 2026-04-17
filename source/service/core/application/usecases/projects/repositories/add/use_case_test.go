package add_test

import (
	"context"
	"errors"
	"testing"

	addrepositories "naokiagents/service/core/application/usecases/projects/repositories/add"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/project"
)

func projectFound() *testutil.MockProjectRepository {
	return &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1", Name: "my-project"}, nil
		},
		AddRepositoriesFn: func(_ context.Context, rr []project.Repository) error {
			for i := range rr {
				rr[i].ID = "r-new"
				if i > 0 {
					rr[i].ID = "r-new-2"
				}
			}
			return nil
		},
	}
}

func TestExecute_HappyPath(t *testing.T) {
	uc := addrepositories.NewUseCase(projectFound())

	resp, err := uc.Execute(context.Background(), addrepositories.Command{
		OrganizationID: "org-1",
		ProjectID:      "p-1",
		Repos: []addrepositories.RepoRef{
			{LocalPath: "/repo", Remote: "", BaseBranch: "develop"},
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
	if resp.Repositories[0].BaseBranch != "develop" {
		t.Errorf("Repositories[0].BaseBranch = %q, want %q", resp.Repositories[0].BaseBranch, "develop")
	}
	if resp.Repositories[1].BaseBranch != "main" {
		t.Errorf("Repositories[1].BaseBranch = %q, want %q", resp.Repositories[1].BaseBranch, "main")
	}
	if resp.Repositories[0].ID != "r-new" || resp.Repositories[1].ID != "r-new-2" {
		t.Errorf("IDs = %q, %q, want r-new, r-new-2", resp.Repositories[0].ID, resp.Repositories[1].ID)
	}
}

func TestExecute_GetByIDError(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return nil, errors.New("db error")
		},
	}
	uc := addrepositories.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), addrepositories.Command{
		OrganizationID: "org-1", ProjectID: "p-1",
		Repos: []addrepositories.RepoRef{{LocalPath: "/repo"}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ProjectNotFound(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return nil, nil
		},
	}
	uc := addrepositories.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), addrepositories.Command{
		OrganizationID: "org-1", ProjectID: "missing",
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
	uc := addrepositories.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), addrepositories.Command{
		OrganizationID: "org-1", ProjectID: "p-1",
		Repos: []addrepositories.RepoRef{{LocalPath: "/repo"}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
