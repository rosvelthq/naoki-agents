package get_test

import (
	"context"
	"errors"
	"testing"

	getproject "naokiagents/service/core/application/usecases/projects/get"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/project"
)

func TestExecute_HappyPath(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1", Name: "my-project", BaseBranch: "main"}, nil
		},
		ListRepositoriesFn: func(_ context.Context, _ string, _, _ int) ([]project.Repository, int, error) {
			return []project.Repository{{LocalPath: "/repo"}}, 1, nil
		},
		ListDirectivesFn: func(_ context.Context, _ string, _ *project.DirectiveKind, _, _ int) ([]project.Directive, int, error) {
			return []project.Directive{{Kind: project.DirectiveCommand, Name: "build", Content: "make"}}, 1, nil
		},
	}
	uc := getproject.NewUseCase(projects)

	resp, err := uc.Execute(context.Background(), getproject.Command{OrganizationID: "org-1", ProjectID: "p-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Name != "my-project" {
		t.Errorf("Name = %q, want %q", resp.Name, "my-project")
	}
	if len(resp.Repositories) != 1 {
		t.Fatalf("len(Repositories) = %d, want 1", len(resp.Repositories))
	}
	if resp.Repositories[0].LocalPath != "/repo" {
		t.Errorf("Repositories[0].LocalPath = %q, want %q", resp.Repositories[0].LocalPath, "/repo")
	}
	if len(resp.Directives) != 1 {
		t.Fatalf("len(Directives) = %d, want 1", len(resp.Directives))
	}
}

func TestExecute_GetByIDError(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return nil, errors.New("db error")
		},
	}
	uc := getproject.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), getproject.Command{OrganizationID: "org-1", ProjectID: "p-1"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ListDirectivesFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1", Name: "x"}, nil
		},
		ListRepositoriesFn: func(_ context.Context, _ string, _, _ int) ([]project.Repository, int, error) {
			return []project.Repository{}, 0, nil
		},
		ListDirectivesFn: func(_ context.Context, _ string, _ *project.DirectiveKind, _, _ int) ([]project.Directive, int, error) {
			return nil, 0, errors.New("db error")
		},
	}
	uc := getproject.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), getproject.Command{OrganizationID: "org-1", ProjectID: "p-1"})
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
	uc := getproject.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), getproject.Command{OrganizationID: "org-1", ProjectID: "missing"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ListReposFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1", Name: "x"}, nil
		},
		ListRepositoriesFn: func(_ context.Context, _ string, _, _ int) ([]project.Repository, int, error) {
			return nil, 0, errors.New("db error")
		},
	}
	uc := getproject.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), getproject.Command{OrganizationID: "org-1", ProjectID: "p-1"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
