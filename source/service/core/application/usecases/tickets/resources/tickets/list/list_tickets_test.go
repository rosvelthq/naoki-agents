package list_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	listtickets "naokiagents/service/core/application/usecases/tickets/resources/tickets/list"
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
		ListByTrackerFn: func(_ context.Context, trackerID string, _, _ int) ([]ticket.Ticket, int, error) {
			return []ticket.Ticket{
				{ID: "t-1", Name: "First", Status: ticket.StatusBacklog, Priority: 1},
				{ID: "t-2", Name: "Second", Status: ticket.StatusInProgress, Priority: 3},
			}, 2, nil
		},
	}

	uc := listtickets.NewUseCase(trackers, tickets)
	resp, err := uc.Execute(context.Background(), listtickets.Command{
		OrganizationID: "org-1",
		TrackerID:      "tracker-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Items) != 2 {
		t.Fatalf("Items len = %d, want 2", len(resp.Items))
	}
	if resp.Items[0].ID != "t-1" {
		t.Errorf("Items[0].ID = %q, want %q", resp.Items[0].ID, "t-1")
	}
	if resp.Items[0].Name != "First" {
		t.Errorf("Items[0].Name = %q, want %q", resp.Items[0].Name, "First")
	}
	if resp.Items[0].Status != "BACKLOG" {
		t.Errorf("Items[0].Status = %q, want %q", resp.Items[0].Status, "BACKLOG")
	}
	if resp.Items[1].Priority != 3 {
		t.Errorf("Items[1].Priority = %d, want %d", resp.Items[1].Priority, 3)
	}
}

func TestExecute_TrackerNotFound(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return nil, errors.New("tracker not found")
		},
	}

	uc := listtickets.NewUseCase(trackers, &testutil.MockTicketRepository{})
	_, err := uc.Execute(context.Background(), listtickets.Command{
		OrganizationID: "org-1",
		TrackerID:      "nope",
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

	uc := listtickets.NewUseCase(trackers, &testutil.MockTicketRepository{})
	_, err := uc.Execute(context.Background(), listtickets.Command{
		OrganizationID: "org-1",
		TrackerID:      "tracker-1",
	})
	if err == nil {
		t.Fatal("expected error for org mismatch, got nil")
	}
}
