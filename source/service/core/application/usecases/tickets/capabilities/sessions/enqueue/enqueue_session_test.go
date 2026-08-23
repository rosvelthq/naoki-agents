package enqueue_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/testutil"
	enqueuesession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/enqueue"
	"naokiagents/service/core/domain/ticket"
)

func TestNewUseCase_PanicsOnNilRequired(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = enqueuesession.NewUseCase(nil, &testutil.MockTicketMemberRepository{}, &testutil.MockSessionStateRepository{}, "mock/model")
}

func TestExecute_EnqueuesWithAfterTurnDelivery(t *testing.T) {
	t.Parallel()
	chatID := "thread-chat"
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, OrganizationID: "org", Kind: ticket.KindInteractive, Status: ticket.StatusInProgress}, nil
		},
		CreateMessageFn: func(_ context.Context, _ ticket.Message) (string, time.Time, error) {
			return "msg-1", time.Now().UTC(), nil
		},
	}
	var enqueued ticket.SessionInboundEnqueue
	state := &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(_ context.Context, ticketID string) (*ticket.SessionState, error) {
			return &ticket.SessionState{
				TicketID:     ticketID,
				ChatThreadID: &chatID,
			}, nil
		},
		EnqueueInboundFn: func(_ context.Context, in ticket.SessionInboundEnqueue) (*ticket.SessionInbound, error) {
			enqueued = in
			return &ticket.SessionInbound{ID: "in-1", Delivery: in.Delivery}, nil
		},
	}
	uc := enqueuesession.NewUseCase(tickets, &testutil.MockTicketMemberRepository{}, state, "mock/model")
	resp, err := uc.Execute(context.Background(), enqueuesession.Command{
		AccountID: "a", TicketID: "t1", Content: "hello",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if resp.InboundID != "in-1" || resp.MessageID != "msg-1" {
		t.Fatalf("resp=%+v", resp)
	}
	if resp.Delivery != string(ticket.SessionInboundAfterTurn) {
		t.Fatalf("resp=%+v", resp)
	}
	if enqueued.Delivery != ticket.SessionInboundAfterTurn {
		t.Fatalf("enqueued=%+v", enqueued)
	}
}

func TestExecute_RollsBackMessageWhenEnqueueFails(t *testing.T) {
	t.Parallel()
	chatID := "thread-chat"
	deleted := false
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, OrganizationID: "org", Kind: ticket.KindInteractive, Status: ticket.StatusInProgress}, nil
		},
		CreateMessageFn: func(_ context.Context, _ ticket.Message) (string, time.Time, error) {
			return "msg-1", time.Now().UTC(), nil
		},
		DeleteUserMessageFn: func(_ context.Context, messageID string) error {
			if messageID != "msg-1" {
				t.Fatalf("messageID=%q", messageID)
			}
			deleted = true
			return nil
		},
	}
	state := &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(_ context.Context, ticketID string) (*ticket.SessionState, error) {
			return &ticket.SessionState{
				TicketID:     ticketID,
				ChatThreadID: &chatID,
			}, nil
		},
		EnqueueInboundFn: func(_ context.Context, _ ticket.SessionInboundEnqueue) (*ticket.SessionInbound, error) {
			return nil, errors.New("enqueue failed")
		},
	}
	uc := enqueuesession.NewUseCase(tickets, &testutil.MockTicketMemberRepository{}, state, "mock/model")
	_, err := uc.Execute(context.Background(), enqueuesession.Command{
		AccountID: "a", TicketID: "t1", Content: "hello",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if !deleted {
		t.Fatal("expected message rollback")
	}
}
