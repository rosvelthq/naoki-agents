package remove_test

import (
	"context"
	"errors"
	"testing"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/usecases/testutil"
	removerelation "naokiagents/service/core/application/usecases/tickets/resources/relations/remove"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
)

func TestExecute_HappyPath(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetRelationByIDFn: func(_ context.Context, id string) (*ticket.Relation, error) {
			return &ticket.Relation{
				ID:           id,
				FromTicketID: "t-from",
				ToTicketID:   "t-to",
				Type:         ticket.RelationBlockedBy,
			}, nil
		},
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, TicketTrackerID: "tracker-1"}, nil
		},
		RemoveRelationFn: func(_ context.Context, id string) error {
			if id != "rel-1" {
				t.Errorf("RelationID = %q, want %q", id, "rel-1")
			}
			return nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id}, nil
		},
	}

	uc := removerelation.NewUseCase(trackers, tickets, broadcastutil.NoopBroadcast)
	_, err := uc.Execute(context.Background(), removerelation.Command{
		AccountID:  "a-1",
		RelationID: "rel-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestExecute_RepoError(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetRelationByIDFn: func(_ context.Context, _ string) (*ticket.Relation, error) {
			return &ticket.Relation{ID: "rel-1", FromTicketID: "t-from", ToTicketID: "t-to", Type: ticket.RelationBlockedBy}, nil
		},
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, TicketTrackerID: "tracker-1"}, nil
		},
		RemoveRelationFn: func(_ context.Context, _ string) error {
			return errors.New("db error")
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id}, nil
		},
	}

	uc := removerelation.NewUseCase(trackers, tickets, broadcastutil.NoopBroadcast)
	_, err := uc.Execute(context.Background(), removerelation.Command{
		AccountID:  "a-1",
		RelationID: "rel-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
