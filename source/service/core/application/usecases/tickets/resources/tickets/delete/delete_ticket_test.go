package delete_test

import (
	"context"
	"errors"
	"testing"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/usecases/testutil"
	deleteticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/delete"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
)

func TestExecute_HappyPath(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              id,
				TicketTrackerID: "tracker-1",
				Name:            "To delete",
				Status:          ticket.StatusBacklog,
			}, nil
		},
		DeleteFn: func(_ context.Context, id string) error {
			if id != "ticket-1" {
				t.Errorf("Delete ID = %q, want %q", id, "ticket-1")
			}
			return nil
		},
	}

	uc := deleteticket.NewUseCase(trackers, tickets, broadcastutil.NoopBroadcast)
	_, err := uc.Execute(context.Background(), deleteticket.Command{
		OrganizationID: "org-1",
		TicketID:       "ticket-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestExecute_TicketNotFound(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return nil, nil
		},
	}

	uc := deleteticket.NewUseCase(trackers, tickets, broadcastutil.NoopBroadcast)
	_, err := uc.Execute(context.Background(), deleteticket.Command{
		OrganizationID: "org-1",
		TicketID:       "nonexistent",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_DeleteFails(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              id,
				TicketTrackerID: "tracker-1",
				Name:            "To delete",
				Status:          ticket.StatusBacklog,
			}, nil
		},
		DeleteFn: func(_ context.Context, _ string) error {
			return errors.New("delete failed")
		},
	}

	uc := deleteticket.NewUseCase(trackers, tickets, broadcastutil.NoopBroadcast)
	_, err := uc.Execute(context.Background(), deleteticket.Command{
		OrganizationID: "org-1",
		TicketID:       "ticket-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
