package delete_test

import (
	"context"
	"errors"
	"testing"

	deleteproject "naokiagents/service/core/application/usecases/projects/delete"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/organization"
)

func TestExecute_HappyPath(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return &organization.Organization{ID: "org-1"}, nil
		},
	}
	projects := &testutil.MockProjectRepository{
		DeleteFn: func(_ context.Context, _, _ string) error { return nil },
	}
	uc := deleteproject.NewUseCase(orgs, projects)

	_, err := uc.Execute(context.Background(), deleteproject.Command{
		AccountID: "a-1", Name: "my-project",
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
	uc := deleteproject.NewUseCase(orgs, &testutil.MockProjectRepository{})

	_, err := uc.Execute(context.Background(), deleteproject.Command{
		AccountID: "a-1", Name: "my-project",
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
	uc := deleteproject.NewUseCase(orgs, &testutil.MockProjectRepository{})

	_, err := uc.Execute(context.Background(), deleteproject.Command{
		AccountID: "a-1", Name: "my-project",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_DeleteFails(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return &organization.Organization{ID: "org-1"}, nil
		},
	}
	projects := &testutil.MockProjectRepository{
		DeleteFn: func(_ context.Context, _, _ string) error {
			return errors.New("not found")
		},
	}
	uc := deleteproject.NewUseCase(orgs, projects)

	_, err := uc.Execute(context.Background(), deleteproject.Command{
		AccountID: "a-1", Name: "my-project",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
