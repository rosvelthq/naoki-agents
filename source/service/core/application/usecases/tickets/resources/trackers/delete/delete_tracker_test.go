package delete_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	deletetracker "naokiagents/service/core/application/usecases/tickets/resources/trackers/delete"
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
		DeleteFn: func(_ context.Context, id string) error {
			return nil
		},
	}

	uc := deletetracker.NewUseCase(trackers)
	_, err := uc.Execute(context.Background(), deletetracker.Command{OrganizationID: "org-1", TrackerID: "t-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestExecute_TrackerNotFound(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return nil, nil
		},
	}
	uc := deletetracker.NewUseCase(trackers)
	_, err := uc.Execute(context.Background(), deletetracker.Command{OrganizationID: "org-1", TrackerID: "nonexistent"})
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
			}, nil
		},
	}
	uc := deletetracker.NewUseCase(trackers)
	_, err := uc.Execute(context.Background(), deletetracker.Command{OrganizationID: "org-1", TrackerID: "t-1"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_DeleteFails(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "t-1", OrganizationID: "org-1"}, nil
		},
		DeleteFn: func(_ context.Context, _ string) error {
			return errors.New("db error")
		},
	}
	uc := deletetracker.NewUseCase(trackers)
	_, err := uc.Execute(context.Background(), deletetracker.Command{OrganizationID: "org-1", TrackerID: "t-1"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
