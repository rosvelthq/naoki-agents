package get_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	gettracker "naokiagents/service/core/application/usecases/tickets/resources/trackers/get"
	"naokiagents/service/core/domain/tickettracker"
)

func TestExecute_HappyPath(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{
				ID:             "t-1",
				OrganizationID: "org-1",
				Name:           "Backlog",
				Alias:          "backlog",
				Integration:    tickettracker.IntegrationInternal,
			}, nil
		},
	}

	uc := gettracker.NewUseCase(trackers)
	resp, err := uc.Execute(context.Background(), gettracker.Command{OrganizationID: "org-1", TrackerID: "t-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "t-1" {
		t.Errorf("ID = %q, want %q", resp.ID, "t-1")
	}
	if resp.Name != "Backlog" {
		t.Errorf("Name = %q, want %q", resp.Name, "Backlog")
	}
	if resp.Alias != "backlog" {
		t.Errorf("Alias = %q, want %q", resp.Alias, "backlog")
	}
	if resp.Integration != string(tickettracker.IntegrationInternal) {
		t.Errorf("Integration = %q, want %q", resp.Integration, tickettracker.IntegrationInternal)
	}
}

func TestExecute_TrackerNotFound(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return nil, nil
		},
	}
	uc := gettracker.NewUseCase(trackers)
	_, err := uc.Execute(context.Background(), gettracker.Command{OrganizationID: "org-1", TrackerID: "nonexistent"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_WrongOrganization(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{
				ID:             "t-1",
				OrganizationID: "org-other",
				Name:           "Backlog",
			}, nil
		},
	}
	uc := gettracker.NewUseCase(trackers)
	_, err := uc.Execute(context.Background(), gettracker.Command{OrganizationID: "org-1", TrackerID: "t-1"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
