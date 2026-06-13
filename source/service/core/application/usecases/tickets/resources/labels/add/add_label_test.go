package add_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	addlabel "naokiagents/service/core/application/usecases/tickets/resources/labels/add"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
)

func TestExecute_HappyPath(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "t-1", TicketTrackerID: "tracker-1"}, nil
		},
		AddLabelFn: func(_ context.Context, ticketID, label string) error {
			if ticketID != "t-1" {
				t.Errorf("TicketID = %q, want %q", ticketID, "t-1")
			}
			if label != "bug" {
				t.Errorf("Label = %q, want %q", label, "bug")
			}
			return nil
		},
	}

	uc := addlabel.NewUseCase(trackers, tickets)
	_, err := uc.Execute(context.Background(), addlabel.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
		Label:          "bug",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestExecute_RepoError(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "t-1", TicketTrackerID: "tracker-1"}, nil
		},
		AddLabelFn: func(_ context.Context, _, _ string) error {
			return errors.New("db error")
		},
	}

	uc := addlabel.NewUseCase(trackers, tickets)
	_, err := uc.Execute(context.Background(), addlabel.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
		Label:          "bug",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
