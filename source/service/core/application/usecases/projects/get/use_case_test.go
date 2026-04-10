package get_test

import (
	"context"
	"errors"
	"testing"

	getproject "naokiagents/service/core/application/usecases/projects/get"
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
			return &project.Project{ID: "p-1", Name: "my-project", BaseBranch: "main"}, nil
		},
		ListRepositoriesFn: func(_ context.Context, _ string) ([]project.Repository, error) {
			return []project.Repository{{LocalPath: "/repo"}}, nil
		},
		ListIssTrackersFn: func(_ context.Context, _ string) ([]project.IssTracker, error) {
			return []project.IssTracker{{Adapter: "jira", DashboardID: "J-1", Enabled: true}}, nil
		},
		ListDirectivesFn: func(_ context.Context, _ string, _ *project.DirectiveKind) ([]project.Directive, error) {
			return []project.Directive{{Kind: project.DirectiveCommand, Name: "build", Content: "make"}}, nil
		},
	}
	uc := getproject.NewUseCase(orgFound(), projects)

	resp, err := uc.Execute(context.Background(), getproject.Command{AccountID: "a-1", Name: "my-project"})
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
	if len(resp.IssTrackers) != 1 {
		t.Fatalf("len(IssTrackers) = %d, want 1", len(resp.IssTrackers))
	}
	if len(resp.Directives) != 1 {
		t.Fatalf("len(Directives) = %d, want 1", len(resp.Directives))
	}
}

func TestExecute_OrgLookupError(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return nil, errors.New("db connection lost")
		},
	}
	uc := getproject.NewUseCase(orgs, &testutil.MockProjectRepository{})

	_, err := uc.Execute(context.Background(), getproject.Command{AccountID: "a-1", Name: "x"})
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
	uc := getproject.NewUseCase(orgFound(), projects)

	_, err := uc.Execute(context.Background(), getproject.Command{AccountID: "a-1", Name: "x"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ListIssTrackersFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1", Name: "x"}, nil
		},
		ListRepositoriesFn: func(_ context.Context, _ string) ([]project.Repository, error) {
			return []project.Repository{}, nil
		},
		ListIssTrackersFn: func(_ context.Context, _ string) ([]project.IssTracker, error) {
			return nil, errors.New("db error")
		},
	}
	uc := getproject.NewUseCase(orgFound(), projects)

	_, err := uc.Execute(context.Background(), getproject.Command{AccountID: "a-1", Name: "x"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ListDirectivesFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1", Name: "x"}, nil
		},
		ListRepositoriesFn: func(_ context.Context, _ string) ([]project.Repository, error) {
			return []project.Repository{}, nil
		},
		ListIssTrackersFn: func(_ context.Context, _ string) ([]project.IssTracker, error) {
			return []project.IssTracker{}, nil
		},
		ListDirectivesFn: func(_ context.Context, _ string, _ *project.DirectiveKind) ([]project.Directive, error) {
			return nil, errors.New("db error")
		},
	}
	uc := getproject.NewUseCase(orgFound(), projects)

	_, err := uc.Execute(context.Background(), getproject.Command{AccountID: "a-1", Name: "x"})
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
	uc := getproject.NewUseCase(orgs, &testutil.MockProjectRepository{})

	_, err := uc.Execute(context.Background(), getproject.Command{AccountID: "a-1", Name: "x"})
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
	uc := getproject.NewUseCase(orgFound(), projects)

	_, err := uc.Execute(context.Background(), getproject.Command{AccountID: "a-1", Name: "missing"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ListReposFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1", Name: "x"}, nil
		},
		ListRepositoriesFn: func(_ context.Context, _ string) ([]project.Repository, error) {
			return nil, errors.New("db error")
		},
	}
	uc := getproject.NewUseCase(orgFound(), projects)

	_, err := uc.Execute(context.Background(), getproject.Command{AccountID: "a-1", Name: "x"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
