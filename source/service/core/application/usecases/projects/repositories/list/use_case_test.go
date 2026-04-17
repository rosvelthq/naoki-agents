package list_test

import (
	"context"
	"errors"
	"testing"

	listrepositories "naokiagents/service/core/application/usecases/projects/repositories/list"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/project"
)

func TestExecute_HappyPath(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
		ListRepositoriesFn: func(_ context.Context, _ string, _, _ int) ([]project.Repository, int, error) {
			return []project.Repository{
				{ID: "r-1", LocalPath: "/repo", Remote: "", BaseBranch: "main"},
				{ID: "r-2", LocalPath: "", Remote: "https://github.com/org/repo.git", BaseBranch: "develop"},
			}, 2, nil
		},
	}
	uc := listrepositories.NewUseCase(projects)

	resp, err := uc.Execute(context.Background(), listrepositories.Command{
		OrganizationID: "org-1", ProjectID: "p-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Repositories) != 2 {
		t.Fatalf("len(Repositories) = %d, want 2", len(resp.Repositories))
	}
}

func TestExecute_GetByIDError(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return nil, errors.New("db error")
		},
	}
	uc := listrepositories.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), listrepositories.Command{
		OrganizationID: "org-1", ProjectID: "p-1",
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
	uc := listrepositories.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), listrepositories.Command{
		OrganizationID: "org-1", ProjectID: "missing",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ListFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
		ListRepositoriesFn: func(_ context.Context, _ string, _, _ int) ([]project.Repository, int, error) {
			return nil, 0, errors.New("db error")
		},
	}
	uc := listrepositories.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), listrepositories.Command{
		OrganizationID: "org-1", ProjectID: "p-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
