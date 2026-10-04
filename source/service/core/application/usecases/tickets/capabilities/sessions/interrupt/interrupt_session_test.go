package interrupt_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/services/sessions/turngate"
	"naokiagents/service/core/application/usecases/testutil"
	interruptsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/interrupt"
	"naokiagents/service/core/domain/ticket"
)

func TestNewUseCase_PanicsOnNilRequired(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = interruptsession.NewUseCase(nil, &testutil.MockTicketMemberRepository{}, &testutil.MockSessionStateRepository{}, &testutil.MockConversationHistory{}, nil)
}

func TestExecute_InterruptsActiveTurn(t *testing.T) {
	t.Parallel()
	chatID := "thread-chat"
	sendID := "lease-1"
	gate := turngate.NewService()
	ctx, end := gate.Begin(context.Background(), "t1")
	defer end()

	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, Kind: ticket.KindInteractive, Status: ticket.StatusInProgress}, nil
		},
	}
	state := &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(_ context.Context, ticketID string) (*ticket.SessionState, error) {
			return &ticket.SessionState{
				TicketID:      ticketID,
				ChatThreadID:  &chatID,
				CurrentSendID: &sendID,
			}, nil
		},
	}
	uc := interruptsession.NewUseCase(tickets, &testutil.MockTicketMemberRepository{}, state, &testutil.MockConversationHistory{}, gate)
	resp, err := uc.Execute(context.Background(), interruptsession.Command{AccountID: "a", TicketID: "t1"})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !resp.Interrupted || !resp.LeaseHeld {
		t.Fatalf("resp=%+v", resp)
	}
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatalf("turn ctx err=%v, want canceled", ctx.Err())
	}
}
