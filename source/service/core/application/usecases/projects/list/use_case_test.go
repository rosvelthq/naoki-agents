package list_test

import (
	"context"
	"errors"
	"testing"

	listprojects "naokiagents/service/core/application/usecases/projects/list"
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
		ListFn: func(_ context.Context, _ string) ([]project.Summary, error) {
			return []project.Summary{
				{Name: "proj-a", Repositories: 2, IssTrackers: 1},
				{Name: "proj-b", Repositories: 0, IssTrackers: 0},
			}, nil
		},
	}
	uc := listprojects.NewUseCase(orgs, projects)

	resp, err := uc.Execute(context.Background(), listprojects.Command{AccountID: "a-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Items) != 2 {
		t.Fatalf("len(Items) = %d, want 2", len(resp.Items))
	}
	if resp.Items[0].Name != "proj-a" {
		t.Errorf("Items[0].Name = %q, want %q", resp.Items[0].Name, "proj-a")
	}
	if resp.Items[0].Repositories != 2 {
		t.Errorf("Items[0].Repositories = %d, want 2", resp.Items[0].Repositories)
	}
}

func TestExecute_EmptyList(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return &organization.Organization{ID: "org-1"}, nil
		},
	}
	projects := &testutil.MockProjectRepository{
		ListFn: func(_ context.Context, _ string) ([]project.Summary, error) {
			return []project.Summary{}, nil
		},
	}
	uc := listprojects.NewUseCase(orgs, projects)

	resp, err := uc.Execute(context.Background(), listprojects.Command{AccountID: "a-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Items) != 0 {
		t.Errorf("len(Items) = %d, want 0", len(resp.Items))
	}
}

func TestExecute_OrgLookupError(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return nil, errors.New("db connection lost")
		},
	}
	uc := listprojects.NewUseCase(orgs, &testutil.MockProjectRepository{})

	_, err := uc.Execute(context.Background(), listprojects.Command{AccountID: "a-1"})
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
	uc := listprojects.NewUseCase(orgs, &testutil.MockProjectRepository{})

	_, err := uc.Execute(context.Background(), listprojects.Command{AccountID: "a-1"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ListFails(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return &organization.Organization{ID: "org-1"}, nil
		},
	}
	projects := &testutil.MockProjectRepository{
		ListFn: func(_ context.Context, _ string) ([]project.Summary, error) {
			return nil, errors.New("db error")
		},
	}
	uc := listprojects.NewUseCase(orgs, projects)

	_, err := uc.Execute(context.Background(), listprojects.Command{AccountID: "a-1"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
