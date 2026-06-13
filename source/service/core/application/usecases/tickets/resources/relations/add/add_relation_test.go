package add_test

import (
	"context"
	"errors"
	"testing"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/usecases/testutil"
	addrelation "naokiagents/service/core/application/usecases/tickets/resources/relations/add"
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
		AddRelationFn: func(_ context.Context, r ticket.Relation) (string, error) {
			if r.FromTicketID != "t-1" {
				t.Errorf("FromTicketID = %q, want %q", r.FromTicketID, "t-1")
			}
			if r.ToTicketID != "t-2" {
				t.Errorf("ToTicketID = %q, want %q", r.ToTicketID, "t-2")
			}
			return "rel-1", nil
		},
	}

	uc := addrelation.NewUseCase(trackers, tickets, broadcastutil.NoopBroadcast)
	resp, err := uc.Execute(context.Background(), addrelation.Command{
		OrganizationID: "org-1",
		FromTicketID:   "t-1",
		ToTicketID:     "t-2",
		Type:           "blocks",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "rel-1" {
		t.Errorf("ID = %q, want %q", resp.ID, "rel-1")
	}
}

func TestExecute_ChildOf_EmitsDecomposedEvent(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{OrganizationID: "org-1"}, nil
		},
	}

	listChildrenCalled := false
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "child-1", TicketTrackerID: "tracker-1"}, nil
		},
		AddRelationFn: func(_ context.Context, _ ticket.Relation) (string, error) {
			return "rel-1", nil
		},
		ListChildrenFn: func(_ context.Context, parentID string) ([]ticket.Relation, error) {
			listChildrenCalled = true
			if parentID != "parent-1" {
				t.Errorf("ListChildren parentID = %q, want %q", parentID, "parent-1")
			}
			return []ticket.Relation{
				{ID: "rel-1", FromTicketID: "child-1", ToTicketID: "parent-1", Type: ticket.RelationChildOf},
				{ID: "rel-0", FromTicketID: "child-0", ToTicketID: "parent-1", Type: ticket.RelationChildOf},
			}, nil
		},
	}

	uc := addrelation.NewUseCase(trackers, tickets, broadcastutil.NoopBroadcast)
	resp, err := uc.Execute(context.Background(), addrelation.Command{
		OrganizationID: "org-1",
		FromTicketID:   "child-1",
		ToTicketID:     "parent-1",
		Type:           string(ticket.RelationChildOf),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !listChildrenCalled {
		t.Error("expected ListChildren to be called")
	}
	if resp.DecomposedEvent == nil {
		t.Fatal("expected DecomposedEvent, got nil")
	}
	evt := resp.DecomposedEvent
	if evt.ParentID != "parent-1" {
		t.Errorf("ParentID = %q, want %q", evt.ParentID, "parent-1")
	}
	if len(evt.ChildIDs) != 2 {
		t.Fatalf("ChildIDs len = %d, want 2", len(evt.ChildIDs))
	}
	if evt.ChildIDs[0] != "child-1" || evt.ChildIDs[1] != "child-0" {
		t.Errorf("ChildIDs = %v, want [child-1 child-0]", evt.ChildIDs)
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
		AddRelationFn: func(_ context.Context, _ ticket.Relation) (string, error) {
			return "", errors.New("db error")
		},
	}

	uc := addrelation.NewUseCase(trackers, tickets, broadcastutil.NoopBroadcast)
	_, err := uc.Execute(context.Background(), addrelation.Command{
		OrganizationID: "org-1",
		FromTicketID:   "t-1",
		ToTicketID:     "t-2",
		Type:           "blocks",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
