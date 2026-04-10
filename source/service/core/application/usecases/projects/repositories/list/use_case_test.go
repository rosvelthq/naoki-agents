package list_test

import (
	"context"
	"errors"
	"testing"

	listrepositories "naokiagents/service/core/application/usecases/projects/repositories/list"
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
		ListRepositoriesFn: func(_ context.Context, _ string) ([]project.Repository, error) {
			return []project.Repository{
				{LocalPath: "/repo", Remote: ""},
				{LocalPath: "", Remote: "https://github.com/org/repo.git"},
			}, nil
		},
	}
	uc := listrepositories.NewUseCase(projects, orgFound())

	resp, err := uc.Execute(context.Background(), listrepositories.Command{
		AccountID: "a-1", ProjectName: "my-project",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Repositories) != 2 {
		t.Fatalf("len(Repositories) = %d, want 2", len(resp.Repositories))
	}
}

func TestExecute_OrgLookupError(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return nil, errors.New("db connection lost")
		},
	}
	uc := listrepositories.NewUseCase(&testutil.MockProjectRepository{}, orgs)

	_, err := uc.Execute(context.Background(), listrepositories.Command{
		AccountID: "a-1", ProjectName: "my-project",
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
	uc := listrepositories.NewUseCase(&testutil.MockProjectRepository{}, orgs)

	_, err := uc.Execute(context.Background(), listrepositories.Command{
		AccountID: "a-1", ProjectName: "my-project",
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
	uc := listrepositories.NewUseCase(projects, orgFound())

	_, err := uc.Execute(context.Background(), listrepositories.Command{
		AccountID: "a-1", ProjectName: "my-project",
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
	uc := listrepositories.NewUseCase(projects, orgFound())

	_, err := uc.Execute(context.Background(), listrepositories.Command{
		AccountID: "a-1", ProjectName: "missing",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ListFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
		ListRepositoriesFn: func(_ context.Context, _ string) ([]project.Repository, error) {
			return nil, errors.New("db error")
		},
	}
	uc := listrepositories.NewUseCase(projects, orgFound())

	_, err := uc.Execute(context.Background(), listrepositories.Command{
		AccountID: "a-1", ProjectName: "my-project",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
