package get_test

import (
	"context"
	"errors"
	"testing"

	getproject "naokiagents/service/core/application/usecases/projects/resources/projects/get"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/project"
)

func TestExecute_HappyPath(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1", Name: "my-project"}, nil
		},
	}
	uc := getproject.NewUseCase(projects)

	resp, err := uc.Execute(context.Background(), getproject.Command{OrganizationID: "org-1", ProjectID: "p-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "p-1" || resp.Name != "my-project" {
		t.Fatalf("resp = %+v", resp)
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
