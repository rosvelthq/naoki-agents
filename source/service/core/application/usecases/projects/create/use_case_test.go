package create_test

import (
	"context"
	"errors"
	"testing"

	createproject "naokiagents/service/core/application/usecases/projects/create"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/project"
)

func TestExecute_HappyPath(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return &organization.Organization{ID: "org-1"}, nil
		},
	}
	projects := &testutil.MockProjectRepository{
		CreateFn: func(_ context.Context, _ project.Project) (string, error) {
			return "proj-1", nil
		},
	}
	uc := createproject.NewUseCase(orgs, projects)

	resp, err := uc.Execute(context.Background(), createproject.Command{
		AccountID:  "a-1",
		Name:       "my-project",
		BaseBranch: "main",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Name != "my-project" {
		t.Errorf("Name = %q, want %q", resp.Name, "my-project")
	}
	if resp.BaseBranch != "main" {
		t.Errorf("BaseBranch = %q, want %q", resp.BaseBranch, "main")
	}
}

func TestExecute_OrgLookupError(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return nil, errors.New("db connection lost")
		},
	}
	uc := createproject.NewUseCase(orgs, &testutil.MockProjectRepository{})

	_, err := uc.Execute(context.Background(), createproject.Command{
		AccountID: "a-1", Name: "my-project", BaseBranch: "main",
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
	projects := &testutil.MockProjectRepository{}
	uc := createproject.NewUseCase(orgs, projects)

	_, err := uc.Execute(context.Background(), createproject.Command{
		AccountID: "a-1", Name: "my-project", BaseBranch: "main",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_CreateFails(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return &organization.Organization{ID: "org-1"}, nil
		},
	}
	projects := &testutil.MockProjectRepository{
		CreateFn: func(_ context.Context, _ project.Project) (string, error) {
			return "", errors.New("duplicate name")
		},
	}
	uc := createproject.NewUseCase(orgs, projects)

	_, err := uc.Execute(context.Background(), createproject.Command{
		AccountID: "a-1", Name: "my-project", BaseBranch: "main",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
