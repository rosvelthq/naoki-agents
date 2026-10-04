package library

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

func TestFilterOutMessageIDs(t *testing.T) {
	rows := []ticket.Message{
		{ID: "a"},
		{ID: "b"},
		{ID: "c"},
	}
	got := FilterOutMessageIDs(rows, []string{"b"})
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "c" {
		t.Fatalf("got=%+v", got)
	}
}

func TestFilterOutConversationRows(t *testing.T) {
	rows := []conversations.Message{{ID: "visible-1"}, {ID: "pending"}, {ID: "visible-2"}, {ID: "cancelled"}}
	got := FilterOutConversationRows(rows, []string{"pending", "cancelled"})
	if len(got) != 2 || got[0].ID != "visible-1" || got[1].ID != "visible-2" {
		t.Fatalf("got=%+v", got)
	}
}

func TestInboundToLLMMessages(t *testing.T) {
	rows := []ticket.SessionInbound{
		{Content: "  hello  "},
		{Content: "   "},
	}
	got := inboundToLLMMessages(rows)
	if len(got) != 2 {
		t.Fatalf("len=%d", len(got))
	}
	if got[0].Role != output.LLMRoleUser || got[0].Content != "hello" {
		t.Fatalf("got[0]=%+v", got[0])
	}
	if got[1].Content != "(attachment)" {
		t.Fatalf("got[1]=%+v", got[1])
	}
}

func TestHiddenInboundMessageIDs(t *testing.T) {
	state := &testutil.MockSessionStateRepository{
		ListCancelledInboundMessageIDsFn: func(context.Context, string) ([]string, error) {
			return []string{"c1"}, nil
		},
		ListPendingInboundMessageIDsFn: func(context.Context, string) ([]string, error) {
			return []string{"p1"}, nil
		},
	}
	got, err := HiddenInboundMessageIDs(context.Background(), state, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got=%v", got)
	}
}

func TestPromoteClaimedInboundPublishesAt(t *testing.T) {
	msgID := "msg-1"
	var published []string
	tickets := &testutil.MockTicketRepository{
		PublishMessagesFn: func(_ context.Context, messageIDs []string, at time.Time) error {
			if at.IsZero() {
				t.Fatal("expected non-zero at")
			}
			published = append([]string{}, messageIDs...)
			return nil
		},
		GetMessageByIDFn: func(_ context.Context, id string) (*ticket.Message, error) {
			return &ticket.Message{ID: id, ThreadID: "th", Author: ticket.AuthorUser, Message: "queued"}, nil
		},
	}
	rows := []ticket.SessionInbound{{
		Content:   "queued",
		MessageID: &msgID,
	}}
	msgs, err := promoteClaimedInbound(context.Background(), tickets, nil, "ticket-1", rows, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(published) != 1 || published[0] != msgID {
		t.Fatalf("published=%v", published)
	}
	if len(msgs) != 1 || msgs[0].Content != "queued" {
		t.Fatalf("msgs=%+v", msgs)
	}
}
