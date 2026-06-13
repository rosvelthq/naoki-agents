package list_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	listrelations "naokiagents/service/core/application/usecases/tickets/resources/relations/list"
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
		ListRelationsFn: func(_ context.Context, ticketID string, _, _ int) ([]ticket.Relation, int, error) {
			if ticketID != "t-1" {
				t.Errorf("TicketID = %q, want %q", ticketID, "t-1")
			}
			return []ticket.Relation{
				{ID: "rel-1", FromTicketID: "t-1", ToTicketID: "t-2", Type: "blocks"},
			}, 1, nil
		},
	}

	uc := listrelations.NewUseCase(trackers, tickets)
	resp, err := uc.Execute(context.Background(), listrelations.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Items) != 1 {
		t.Fatalf("len(Items) = %d, want 1", len(resp.Items))
	}
	if resp.Items[0].ID != "rel-1" {
		t.Errorf("Items[0].ID = %q, want %q", resp.Items[0].ID, "rel-1")
	}
	if resp.Items[0].Type != "blocks" {
		t.Errorf("Items[0].Type = %q, want %q", resp.Items[0].Type, "blocks")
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
		ListRelationsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Relation, int, error) {
			return nil, 0, errors.New("db error")
		},
	}

	uc := listrelations.NewUseCase(trackers, tickets)
	_, err := uc.Execute(context.Background(), listrelations.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
