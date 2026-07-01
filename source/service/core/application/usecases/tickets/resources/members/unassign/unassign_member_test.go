package unassign_test

import (
	"context"
	"testing"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/usecases/testutil"
	unassignmember "naokiagents/service/core/application/usecases/tickets/resources/members/unassign"
	"naokiagents/service/core/domain/ticket"
)

func TestExecute_RemovesMember(t *testing.T) {
	removed := ""
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "t-1", TicketTrackerID: "tracker-1"}, nil
		},
	}
	ticketMembers := &testutil.MockTicketMemberRepository{
		RemoveFn: func(_ context.Context, _, accountID string) error {
			removed = accountID
			return nil
		},
		ListAccountIDsByTicketIDFn: func(_ context.Context, _ string) ([]string, error) {
			return []string{}, nil
		},
	}

	uc := unassignmember.NewUseCase(tickets, ticketMembers, broadcastutil.NoopBroadcast)
	resp, err := uc.Execute(context.Background(), unassignmember.Command{TicketID: "t-1", AccountID: "acct-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if removed != "acct-1" {
		t.Fatalf("removed = %q, want acct-1", removed)
	}
	if len(resp.AccountIDs) != 0 {
		t.Fatalf("AccountIDs = %v, want empty", resp.AccountIDs)
	}
}

func TestExecute_RequiresAccountID(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "t-1"}, nil
		},
	}
	uc := unassignmember.NewUseCase(tickets, &testutil.MockTicketMemberRepository{}, broadcastutil.NoopBroadcast)
	_, err := uc.Execute(context.Background(), unassignmember.Command{TicketID: "t-1"})
	if err == nil {
		t.Fatal("expected error for empty accountID")
	}
}
