package list_test

import (
	"context"
	"errors"
	"testing"

	listisstrackers "naokiagents/service/core/application/usecases/projects/trackers/list"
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
		ListIssTrackersFn: func(_ context.Context, _ string) ([]project.IssTracker, error) {
			return []project.IssTracker{
				{Adapter: "jira", DashboardID: "J-1", Enabled: true},
			}, nil
		},
	}
	uc := listisstrackers.NewUseCase(projects, orgFound())

	resp, err := uc.Execute(context.Background(), listisstrackers.Command{
		AccountID: "a-1", ProjectName: "my-project",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.IssTrackers) != 1 {
		t.Fatalf("len(IssTrackers) = %d, want 1", len(resp.IssTrackers))
	}
	if !resp.IssTrackers[0].Enabled {
		t.Error("Enabled should be true")
	}
}

func TestExecute_OrgLookupError(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return nil, errors.New("db connection lost")
		},
	}
	uc := listisstrackers.NewUseCase(&testutil.MockProjectRepository{}, orgs)

	_, err := uc.Execute(context.Background(), listisstrackers.Command{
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
	uc := listisstrackers.NewUseCase(&testutil.MockProjectRepository{}, orgs)

	_, err := uc.Execute(context.Background(), listisstrackers.Command{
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
	uc := listisstrackers.NewUseCase(projects, orgFound())

	_, err := uc.Execute(context.Background(), listisstrackers.Command{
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
	uc := listisstrackers.NewUseCase(projects, orgFound())

	_, err := uc.Execute(context.Background(), listisstrackers.Command{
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
		ListIssTrackersFn: func(_ context.Context, _ string) ([]project.IssTracker, error) {
			return nil, errors.New("db error")
		},
	}
	uc := listisstrackers.NewUseCase(projects, orgFound())

	_, err := uc.Execute(context.Background(), listisstrackers.Command{
		AccountID: "a-1", ProjectName: "my-project",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
