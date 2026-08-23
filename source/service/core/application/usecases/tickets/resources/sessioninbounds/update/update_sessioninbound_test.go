package update_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	updatesessioninbound "naokiagents/service/core/application/usecases/tickets/resources/sessioninbounds/update"
	"naokiagents/service/core/domain/ticket"
)

func TestNewUseCase_PanicsOnNilRequired(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = updatesessioninbound.NewUseCase(nil, &testutil.MockTicketMemberRepository{}, &testutil.MockSessionStateRepository{})
}

func TestExecute_UpdatesPendingInboundAndMessage(t *testing.T) {
	t.Parallel()
	msgID := "msg-1"
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id}, nil
		},
		UpdateUserMessageContentFn: func(_ context.Context, messageID, content string) error {
			if messageID != msgID || content != "edited" {
				t.Fatalf("messageID=%q content=%q", messageID, content)
			}
			return nil
		},
	}
	state := &testutil.MockSessionStateRepository{
		GetInboundByIDFn: func(_ context.Context, inboundID string) (*ticket.SessionInbound, error) {
			return &ticket.SessionInbound{
				ID:        inboundID,
				TicketID:  "t1",
				MessageID: &msgID,
				Status:    ticket.SessionInboundPending,
				Delivery:  ticket.SessionInboundAfterTurn,
			}, nil
		},
		UpdateInboundPendingFn: func(_ context.Context, inboundID, content string, attachmentIDs *[]string) (*ticket.SessionInbound, error) {
			if attachmentIDs != nil {
				t.Fatal("content-only update must not pass attachmentIds")
			}
			return &ticket.SessionInbound{
				ID:              inboundID,
				Content:         content,
				AttachmentIDs:   []string{"att-1"},
				Delivery:        ticket.SessionInboundAfterTurn,
			}, nil
		},
	}
	members := &testutil.MockTicketMemberRepository{
		ListAccountIDsByTicketIDFn: func(_ context.Context, _ string) ([]string, error) {
			return []string{"a"}, nil
		},
	}
	uc := updatesessioninbound.NewUseCase(tickets, members, state)
	resp, err := uc.Execute(context.Background(), updatesessioninbound.Command{
		AccountID: "a", TicketID: "t1", InboundID: "in-1", Content: "edited",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if resp.ID != "in-1" || resp.Content != "edited" {
		t.Fatalf("resp=%+v", resp)
	}
	if len(resp.AttachmentIDs) != 1 || resp.AttachmentIDs[0] != "att-1" {
		t.Fatalf("attachments=%v", resp.AttachmentIDs)
	}
}
