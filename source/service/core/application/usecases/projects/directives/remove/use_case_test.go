package remove_test

import (
	"context"
	"errors"
	"testing"

	removedirectives "naokiagents/service/core/application/usecases/projects/directives/remove"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/project"
)

func TestExecute_HappyPath(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
		RemoveDirectiveFn: func(_ context.Context, _, _ string) error {
			return nil
		},
	}
	uc := removedirectives.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), removedirectives.Command{
		OrganizationID: "org-1", ProjectID: "p-1",
		DirectiveID: "d-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestExecute_GetByIDError(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return nil, errors.New("db error")
		},
	}
	uc := removedirectives.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), removedirectives.Command{
		OrganizationID: "org-1", ProjectID: "p-1",
		DirectiveID: "d-1",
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
	uc := removedirectives.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), removedirectives.Command{
		OrganizationID: "org-1", ProjectID: "missing",
		DirectiveID: "d-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_RemoveFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
		RemoveDirectiveFn: func(_ context.Context, _, _ string) error {
			return errors.New("not found")
		},
	}
	uc := removedirectives.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), removedirectives.Command{
		OrganizationID: "org-1", ProjectID: "p-1",
		DirectiveID: "d-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
