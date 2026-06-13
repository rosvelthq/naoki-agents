package create_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	createthread "naokiagents/service/core/application/usecases/tickets/resources/threads/create"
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
		CreateThreadFn: func(_ context.Context, th ticket.Thread) (string, error) {
			if th.TicketID != "t-1" {
				t.Errorf("TicketID = %q, want %q", th.TicketID, "t-1")
			}
			if th.Type != "discussion" {
				t.Errorf("Type = %q, want %q", th.Type, "discussion")
			}
			return "thread-1", nil
		},
	}

	uc := createthread.NewUseCase(trackers, tickets)
	resp, err := uc.Execute(context.Background(), createthread.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
		Type:           "discussion",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "thread-1" {
		t.Errorf("ID = %q, want %q", resp.ID, "thread-1")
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
		CreateThreadFn: func(_ context.Context, _ ticket.Thread) (string, error) {
			return "", errors.New("db error")
		},
	}

	uc := createthread.NewUseCase(trackers, tickets)
	_, err := uc.Execute(context.Background(), createthread.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
		Type:           "discussion",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
