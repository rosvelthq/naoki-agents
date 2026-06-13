package create_test

import (
	"context"
	"errors"
	"testing"

	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/tickettracker"
)

func TestExecute_HappyPath(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		CreateFn: func(_ context.Context, _ project.Project) (string, error) {
			return "proj-1", nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		CreateFn: func(_ context.Context, tt tickettracker.TicketTracker) (string, error) {
			if tt.Integration != tickettracker.IntegrationInternal {
				t.Errorf("Integration = %q, want %q", tt.Integration, tickettracker.IntegrationInternal)
			}
			return "tracker-1", nil
		},
	}
	uc := createproject.NewUseCase(projects, trackers)

	resp, err := uc.Execute(context.Background(), createproject.Command{
		OrganizationID: "org-1",
		Name:           "my-project",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "proj-1" {
		t.Errorf("ID = %q, want %q", resp.ID, "proj-1")
	}
	if resp.Name != "my-project" {
		t.Errorf("Name = %q, want %q", resp.Name, "my-project")
	}
	if resp.TrackerAlias != "my-project" {
		t.Errorf("TrackerAlias = %q, want %q", resp.TrackerAlias, "my-project")
	}
}

func TestExecute_CreateProjectFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		CreateFn: func(_ context.Context, _ project.Project) (string, error) {
			return "", errors.New("duplicate name")
		},
	}
	uc := createproject.NewUseCase(projects, &testutil.MockTicketTrackerRepository{})

	_, err := uc.Execute(context.Background(), createproject.Command{
		OrganizationID: "org-1", Name: "my-project",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_CreateTrackerFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		CreateFn: func(_ context.Context, _ project.Project) (string, error) {
			return "proj-1", nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		CreateFn: func(_ context.Context, _ tickettracker.TicketTracker) (string, error) {
			return "", errors.New("tracker insert failed")
		},
	}
	uc := createproject.NewUseCase(projects, trackers)

	_, err := uc.Execute(context.Background(), createproject.Command{
		OrganizationID: "org-1", Name: "my-project",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
