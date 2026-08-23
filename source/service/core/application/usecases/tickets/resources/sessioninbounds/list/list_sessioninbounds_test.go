package list_test

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/testutil"
	listsessioninbounds "naokiagents/service/core/application/usecases/tickets/resources/sessioninbounds/list"
	"naokiagents/service/core/domain/ticket"
)

func TestNewUseCase_PanicsOnNilRequired(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = listsessioninbounds.NewUseCase(nil, &testutil.MockTicketMemberRepository{}, &testutil.MockSessionStateRepository{})
}

func TestExecute_ListsPendingForMember(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id}, nil
		},
	}
	state := &testutil.MockSessionStateRepository{
		ListInboundPendingFn: func(_ context.Context, ticketID string) ([]ticket.SessionInbound, error) {
			return []ticket.SessionInbound{{
				ID:        "in-1",
				TicketID:  ticketID,
				AccountID: "a",
				Delivery:  ticket.SessionInboundAfterTurn,
				Content:   "queued",
				Status:    ticket.SessionInboundPending,
				CreatedAt: now,
			}}, nil
		},
	}
	members := &testutil.MockTicketMemberRepository{
		ListAccountIDsByTicketIDFn: func(_ context.Context, _ string) ([]string, error) {
			return []string{"a"}, nil
		},
	}
	uc := listsessioninbounds.NewUseCase(tickets, members, state)
	resp, err := uc.Execute(context.Background(), listsessioninbounds.Command{AccountID: "a", TicketID: "t1"})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(resp.Items) != 1 || resp.Items[0].ID != "in-1" {
		t.Fatalf("resp=%+v", resp)
	}
}
