package list_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	listthreads "naokiagents/service/core/application/usecases/tickets/resources/threads/list"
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
		ListThreadsFn: func(_ context.Context, ticketID string, _, _ int) ([]ticket.Thread, int, error) {
			if ticketID != "t-1" {
				t.Errorf("TicketID = %q, want %q", ticketID, "t-1")
			}
			return []ticket.Thread{
				{ID: "thread-1", TicketID: "t-1", Type: "discussion"},
				{ID: "thread-2", TicketID: "t-1", Type: "review"},
			}, 2, nil
		},
	}

	uc := listthreads.NewUseCase(trackers, tickets)
	resp, err := uc.Execute(context.Background(), listthreads.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Items) != 2 {
		t.Fatalf("len(Items) = %d, want 2", len(resp.Items))
	}
	if resp.Items[0].ID != "thread-1" {
		t.Errorf("Items[0].ID = %q, want %q", resp.Items[0].ID, "thread-1")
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
		ListThreadsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Thread, int, error) {
			return nil, 0, errors.New("db error")
		},
	}

	uc := listthreads.NewUseCase(trackers, tickets)
	_, err := uc.Execute(context.Background(), listthreads.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
