package update_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	updateticket "naokiagents/service/core/application/usecases/tickets/update"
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
				Name:            "Old name",
				Description:     "Old desc",
				Status:          ticket.StatusBacklog,
				Priority:        1,
			}, nil
		},
		UpdateFn: func(_ context.Context, tk ticket.Ticket) error {
			if tk.Name != "New name" {
				t.Errorf("Name = %q, want %q", tk.Name, "New name")
			}
			return nil
		},
	}

	uc := updateticket.NewUseCase(trackers, tickets, nil)
	name := "New name"
	resp, err := uc.Execute(context.Background(), updateticket.Command{
		OrganizationID: "org-1",
		TicketID:       "ticket-1",
		Name:           &name,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Name != "New name" {
		t.Errorf("Name = %q, want %q", resp.Name, "New name")
	}
	if resp.ID != "ticket-1" {
		t.Errorf("ID = %q, want %q", resp.ID, "ticket-1")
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

	uc := updateticket.NewUseCase(trackers, tickets, nil)
	_, err := uc.Execute(context.Background(), updateticket.Command{
		OrganizationID: "org-1",
		TicketID:       "nonexistent",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_NoChanges(t *testing.T) {
	updateCalled := false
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
				Name:            "Same name",
				Description:     "Same desc",
				Status:          ticket.StatusBacklog,
				Priority:        1,
			}, nil
		},
		UpdateFn: func(_ context.Context, _ ticket.Ticket) error {
			updateCalled = true
			return nil
		},
	}

	uc := updateticket.NewUseCase(trackers, tickets, nil)
	resp, err := uc.Execute(context.Background(), updateticket.Command{
		OrganizationID: "org-1",
		TicketID:       "ticket-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if updateCalled {
		t.Error("Update should not be called when no fields change")
	}
	if resp.Name != "Same name" {
		t.Errorf("Name = %q, want %q", resp.Name, "Same name")
	}
}

func TestExecute_UpdateFails(t *testing.T) {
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
				Name:            "Old name",
				Status:          ticket.StatusBacklog,
				Priority:        1,
			}, nil
		},
		UpdateFn: func(_ context.Context, _ ticket.Ticket) error {
			return errors.New("update failed")
		},
	}

	uc := updateticket.NewUseCase(trackers, tickets, nil)
	name := "New name"
	_, err := uc.Execute(context.Background(), updateticket.Command{
		OrganizationID: "org-1",
		TicketID:       "ticket-1",
		Name:           &name,
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
