package list_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	listtrackers "naokiagents/service/core/application/usecases/tickets/resources/trackers/list"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/tickettracker"
)

func TestExecute_HappyPath(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, orgID, projectID string) (*project.Project, error) {
			return &project.Project{ID: projectID, OrganizationID: orgID}, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		ListByProjectFn: func(_ context.Context, projectID string, _, _ int) ([]tickettracker.TicketTracker, int, error) {
			return []tickettracker.TicketTracker{
				{ID: "t-1", Name: "Backlog", Alias: "backlog", Integration: tickettracker.IntegrationInternal},
			}, 1, nil
		},
	}

	uc := listtrackers.NewUseCase(projects, trackers)
	resp, err := uc.Execute(context.Background(), listtrackers.Command{OrganizationID: "org-1", ProjectID: "p-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Items) != 1 {
		t.Fatalf("Items = %d, want 1", len(resp.Items))
	}
	if resp.Items[0].Alias != "backlog" {
		t.Errorf("Alias = %q, want %q", resp.Items[0].Alias, "backlog")
	}
}

func TestExecute_ProjectNotFound(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return nil, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{}

	uc := listtrackers.NewUseCase(projects, trackers)
	_, err := uc.Execute(context.Background(), listtrackers.Command{OrganizationID: "org-1", ProjectID: "missing"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ListError(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, orgID, projectID string) (*project.Project, error) {
			return &project.Project{ID: projectID, OrganizationID: orgID}, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		ListByProjectFn: func(_ context.Context, _ string, _, _ int) ([]tickettracker.TicketTracker, int, error) {
			return nil, 0, errors.New("db error")
		},
	}
	uc := listtrackers.NewUseCase(projects, trackers)
	_, err := uc.Execute(context.Background(), listtrackers.Command{OrganizationID: "org-1", ProjectID: "p-1"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
