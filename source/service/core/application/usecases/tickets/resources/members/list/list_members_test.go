package list_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	listmembers "naokiagents/service/core/application/usecases/tickets/resources/members/list"
	"naokiagents/service/core/domain/ticket"
)

func TestExecute_ListsMembers(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "t-1", TicketTrackerID: "tracker-1"}, nil
		},
	}
	ticketMembers := &testutil.MockTicketMemberRepository{
		ListAccountIDsByTicketIDFn: func(_ context.Context, _ string) ([]string, error) {
			return []string{"acct-1", "acct-2"}, nil
		},
	}

	uc := listmembers.NewUseCase(tickets, ticketMembers)
	resp, err := uc.Execute(context.Background(), listmembers.Command{TicketID: "t-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.AccountIDs) != 2 {
		t.Fatalf("AccountIDs = %v, want 2", resp.AccountIDs)
	}
}

func TestExecute_TicketNotFound(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return nil, nil
		},
	}
	uc := listmembers.NewUseCase(tickets, &testutil.MockTicketMemberRepository{})
	_, err := uc.Execute(context.Background(), listmembers.Command{TicketID: "missing"})
	if err == nil {
		t.Fatal("expected error for missing ticket")
	}
}
