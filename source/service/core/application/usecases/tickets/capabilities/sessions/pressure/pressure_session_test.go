package pressure_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	pressuresession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/pressure"
	"naokiagents/service/core/domain/ticket"
)

func TestNewUseCase_PanicsOnNilRequired(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = pressuresession.NewUseCase(nil, &testutil.MockTicketMemberRepository{}, &testutil.MockSessionStateRepository{})
}

func TestExecute_UpdatesPendingDelivery(t *testing.T) {
	t.Parallel()
	chatID := "thread-chat"
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, Kind: ticket.KindInteractive, Status: ticket.StatusInProgress}, nil
		},
	}
	state := &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(_ context.Context, ticketID string) (*ticket.SessionState, error) {
			return &ticket.SessionState{TicketID: ticketID, ChatThreadID: &chatID}, nil
		},
		SetPendingInboundDeliveryFn: func(_ context.Context, _ string, delivery ticket.SessionInboundDelivery) (int, error) {
			if delivery != ticket.SessionInboundNextIteration {
				t.Fatalf("delivery=%q", delivery)
			}
			return 2, nil
		},
	}
	members := &testutil.MockTicketMemberRepository{
		ListAccountIDsByTicketIDFn: func(_ context.Context, _ string) ([]string, error) {
			return []string{"a"}, nil
		},
	}
	uc := pressuresession.NewUseCase(tickets, members, state)
	resp, err := uc.Execute(context.Background(), pressuresession.Command{AccountID: "a", TicketID: "t1"})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if resp.Delivery != string(ticket.SessionInboundNextIteration) || resp.UpdatedCount != 2 {
		t.Fatalf("resp=%+v", resp)
	}
}

func TestExecute_RelaxPendingToAfterTurn(t *testing.T) {
	t.Parallel()
	chatID := "thread-chat"
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, Kind: ticket.KindInteractive, Status: ticket.StatusInProgress}, nil
		},
	}
	state := &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(_ context.Context, ticketID string) (*ticket.SessionState, error) {
			return &ticket.SessionState{TicketID: ticketID, ChatThreadID: &chatID}, nil
		},
		SetPendingInboundDeliveryFn: func(_ context.Context, _ string, delivery ticket.SessionInboundDelivery) (int, error) {
			if delivery != ticket.SessionInboundAfterTurn {
				t.Fatalf("delivery=%q", delivery)
			}
			return 1, nil
		},
	}
	members := &testutil.MockTicketMemberRepository{
		ListAccountIDsByTicketIDFn: func(_ context.Context, _ string) ([]string, error) {
			return []string{"a"}, nil
		},
	}
	uc := pressuresession.NewUseCase(tickets, members, state)
	resp, err := uc.Execute(context.Background(), pressuresession.Command{
		AccountID: "a",
		TicketID:  "t1",
		Mode:      pressuresession.ModeAfterTurn,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if resp.Delivery != string(ticket.SessionInboundAfterTurn) || resp.UpdatedCount != 1 {
		t.Fatalf("resp=%+v", resp)
	}
}
