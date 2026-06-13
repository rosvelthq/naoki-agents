package create_test

import (
	"context"
	"errors"
	"testing"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/usecases/testutil"
	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
)

func TestExecute_HappyPath(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		CreateFn: func(_ context.Context, tk ticket.Ticket) (string, error) {
			if tk.Name != "Fix login bug" {
				t.Errorf("Name = %q, want %q", tk.Name, "Fix login bug")
			}
			return "ticket-1", nil
		},
	}

	uc := createticket.NewUseCase(trackers, tickets, broadcastutil.NoopBroadcast)
	resp, err := uc.Execute(context.Background(), createticket.Command{
		AccountID:      "a-1",
		OrganizationID: "org-1",
		TrackerID:      "tracker-1",
		Name:           "Fix login bug",
		Description:    "Login fails on mobile",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "ticket-1" {
		t.Errorf("ID = %q, want %q", resp.ID, "ticket-1")
	}
	if resp.Status != "BACKLOG" {
		t.Errorf("Status = %q, want %q", resp.Status, "BACKLOG")
	}
}

func TestExecute_TrackerNotFound(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return nil, nil
		},
	}

	uc := createticket.NewUseCase(trackers, &testutil.MockTicketRepository{}, broadcastutil.NoopBroadcast)
	_, err := uc.Execute(context.Background(), createticket.Command{
		AccountID:      "a-1",
		OrganizationID: "org-1",
		TrackerID:      "nope",
		Name:           "Test",
		Description:    "Desc",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_TrackerOrgMismatch(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "other-org"}, nil
		},
	}

	uc := createticket.NewUseCase(trackers, &testutil.MockTicketRepository{}, broadcastutil.NoopBroadcast)
	_, err := uc.Execute(context.Background(), createticket.Command{
		AccountID:      "a-1",
		OrganizationID: "org-1",
		TrackerID:      "tracker-1",
		Name:           "Test",
		Description:    "Desc",
	})
	if err == nil {
		t.Fatal("expected error for org mismatch, got nil")
	}
}

func TestExecute_ValidationFails(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "org-1"}, nil
		},
	}

	uc := createticket.NewUseCase(trackers, &testutil.MockTicketRepository{}, broadcastutil.NoopBroadcast)
	_, err := uc.Execute(context.Background(), createticket.Command{
		AccountID:      "a-1",
		OrganizationID: "org-1",
		TrackerID:      "tracker-1",
		Name:           "",
		Description:    "Missing name",
	})
	if err == nil {
		t.Fatal("expected error for empty name, got nil")
	}
}

func TestExecute_CreateFails(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		CreateFn: func(_ context.Context, _ ticket.Ticket) (string, error) {
			return "", errors.New("insert failed")
		},
	}

	uc := createticket.NewUseCase(trackers, tickets, broadcastutil.NoopBroadcast)
	_, err := uc.Execute(context.Background(), createticket.Command{
		AccountID:      "a-1",
		OrganizationID: "org-1",
		TrackerID:      "tracker-1",
		Name:           "Test",
		Description:    "Desc",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
