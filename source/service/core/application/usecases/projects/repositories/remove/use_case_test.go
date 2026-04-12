package remove_test

import (
	"context"
	"errors"
	"testing"

	removerepositories "naokiagents/service/core/application/usecases/projects/repositories/remove"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/project"
)

func TestExecute_HappyPath(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
		RemoveRepositoriesFn: func(_ context.Context, _ string, _ []string) error { return nil },
	}
	uc := removerepositories.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), removerepositories.Command{
		OrganizationID: "org-1", ProjectID: "p-1", Refs: []string{"/repo"},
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
	uc := removerepositories.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), removerepositories.Command{
		OrganizationID: "org-1", ProjectID: "p-1", Refs: []string{"/repo"},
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
	uc := removerepositories.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), removerepositories.Command{
		OrganizationID: "org-1", ProjectID: "missing", Refs: []string{"/repo"},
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
		RemoveRepositoriesFn: func(_ context.Context, _ string, _ []string) error {
			return errors.New("not found")
		},
	}
	uc := removerepositories.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), removerepositories.Command{
		OrganizationID: "org-1", ProjectID: "p-1", Refs: []string{"/repo"},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
