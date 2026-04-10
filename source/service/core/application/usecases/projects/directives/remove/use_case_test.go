package remove_test

import (
	"context"
	"errors"
	"testing"

	removedirectives "naokiagents/service/core/application/usecases/projects/directives/remove"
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

func TestExecute_HappyPath(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
		RemoveDirectivesFn: func(_ context.Context, _ string, _ project.DirectiveKind, _ string) error {
			return nil
		},
	}
	uc := removedirectives.NewUseCase(orgFound(), projects)

	_, err := uc.Execute(context.Background(), removedirectives.Command{
		AccountID: "a-1", ProjectName: "my-project",
		Kind: project.DirectiveCommand, Name: "build",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestExecute_OrgLookupError(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return nil, errors.New("db connection lost")
		},
	}
	uc := removedirectives.NewUseCase(orgs, &testutil.MockProjectRepository{})

	_, err := uc.Execute(context.Background(), removedirectives.Command{
		AccountID: "a-1", ProjectName: "my-project",
		Kind: project.DirectiveCommand, Name: "build",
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
	uc := removedirectives.NewUseCase(orgs, &testutil.MockProjectRepository{})

	_, err := uc.Execute(context.Background(), removedirectives.Command{
		AccountID: "a-1", ProjectName: "my-project",
		Kind: project.DirectiveCommand, Name: "build",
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
	uc := removedirectives.NewUseCase(orgFound(), projects)

	_, err := uc.Execute(context.Background(), removedirectives.Command{
		AccountID: "a-1", ProjectName: "my-project",
		Kind: project.DirectiveCommand, Name: "build",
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
	uc := removedirectives.NewUseCase(orgFound(), projects)

	_, err := uc.Execute(context.Background(), removedirectives.Command{
		AccountID: "a-1", ProjectName: "missing",
		Kind: project.DirectiveCommand, Name: "build",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_RemoveFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
		RemoveDirectivesFn: func(_ context.Context, _ string, _ project.DirectiveKind, _ string) error {
			return errors.New("not found")
		},
	}
	uc := removedirectives.NewUseCase(orgFound(), projects)

	_, err := uc.Execute(context.Background(), removedirectives.Command{
		AccountID: "a-1", ProjectName: "my-project",
		Kind: project.DirectiveCommand, Name: "build",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
