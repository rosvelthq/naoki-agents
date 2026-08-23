package delete_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	deletesessioninbound "naokiagents/service/core/application/usecases/tickets/resources/sessioninbounds/delete"
	"naokiagents/service/core/domain/ticket"
)

func TestNewUseCase_PanicsOnNilRequired(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = deletesessioninbound.NewUseCase(nil, &testutil.MockTicketMemberRepository{}, &testutil.MockSessionStateRepository{})
}

func TestExecute_CancelsPendingInbound(t *testing.T) {
	t.Parallel()
	cancelled := false
	deletedMsg := ""
	msgID := "msg-1"
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id}, nil
		},
		DeleteUserMessageFn: func(_ context.Context, messageID string) error {
			deletedMsg = messageID
			return nil
		},
	}
	state := &testutil.MockSessionStateRepository{
		GetInboundByIDFn: func(_ context.Context, inboundID string) (*ticket.SessionInbound, error) {
			return &ticket.SessionInbound{
				ID:        inboundID,
				TicketID:  "t1",
				Status:    ticket.SessionInboundPending,
				MessageID: &msgID,
			}, nil
		},
		CancelInboundPendingFn: func(_ context.Context, inboundID string) error {
			if inboundID != "in-1" {
				t.Fatalf("inboundID=%q", inboundID)
			}
			cancelled = true
			return nil
		},
	}
	members := &testutil.MockTicketMemberRepository{
		ListAccountIDsByTicketIDFn: func(_ context.Context, _ string) ([]string, error) {
			return []string{"a"}, nil
		},
	}
	uc := deletesessioninbound.NewUseCase(tickets, members, state)
	_, err := uc.Execute(context.Background(), deletesessioninbound.Command{
		AccountID: "a", TicketID: "t1", InboundID: "in-1",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !cancelled {
		t.Fatal("expected cancel")
	}
	if deletedMsg != "msg-1" {
		t.Fatalf("deletedMsg=%q", deletedMsg)
	}
}
