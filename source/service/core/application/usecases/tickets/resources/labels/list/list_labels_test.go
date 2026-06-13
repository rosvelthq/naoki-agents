package list_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/testutil"
	listlabels "naokiagents/service/core/application/usecases/tickets/resources/labels/list"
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
		ListLabelsFn: func(_ context.Context, ticketID string, _, _ int) ([]ticket.Label, int, error) {
			if ticketID != "t-1" {
				t.Errorf("TicketID = %q, want %q", ticketID, "t-1")
			}
			return []ticket.Label{
				{TicketID: "t-1", Label: "bug", CreatedAt: time.Now()},
				{TicketID: "t-1", Label: "urgent", CreatedAt: time.Now()},
			}, 2, nil
		},
	}

	uc := listlabels.NewUseCase(trackers, tickets)
	resp, err := uc.Execute(context.Background(), listlabels.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Items) != 2 {
		t.Fatalf("len(Items) = %d, want 2", len(resp.Items))
	}
	if resp.Items[0].Label != "bug" {
		t.Errorf("Items[0].Label = %q, want %q", resp.Items[0].Label, "bug")
	}
}

func TestExecute_EmptyList(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "t-1", TicketTrackerID: "tracker-1"}, nil
		},
		ListLabelsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Label, int, error) {
			return nil, 0, nil
		},
	}

	uc := listlabels.NewUseCase(trackers, tickets)
	resp, err := uc.Execute(context.Background(), listlabels.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Items) != 0 {
		t.Errorf("len(Items) = %d, want 0", len(resp.Items))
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
		ListLabelsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Label, int, error) {
			return nil, 0, errors.New("db error")
		},
	}

	uc := listlabels.NewUseCase(trackers, tickets)
	_, err := uc.Execute(context.Background(), listlabels.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
