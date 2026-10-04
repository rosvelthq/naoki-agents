package list_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/testutil"
	listmessages "naokiagents/service/core/application/usecases/tickets/resources/messages/list"
	"naokiagents/service/core/domain/ticket"
)

func TestExecute_HappyPath(t *testing.T) {
	now := time.Now()
	tickets := &testutil.MockTicketRepository{
		ListMessagesFn: func(_ context.Context, threadID string, _, _ int) ([]ticket.Message, int, error) {
			if threadID != "thread-1" {
				t.Errorf("ThreadID = %q, want %q", threadID, "thread-1")
			}
			return []ticket.Message{
				{ID: "msg-1", ThreadID: "thread-1", Author: ticket.AuthorUser, Message: "Hello", CreatedAt: now},
				{
					ID: "msg-2", ThreadID: "thread-1", Author: ticket.AuthorAgent, Message: "Hi", CreatedAt: now,
					ParentMessageID: ptr("msg-1"), AgentID: ptr("agent-1"),
				},
			}, 2, nil
		},
	}

	uc := listmessages.NewUseCase(tickets, nil)
	resp, err := uc.Execute(context.Background(), listmessages.Command{
		AccountID: "a-1",
		ThreadID:  "thread-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Items) != 2 {
		t.Fatalf("len(Items) = %d, want 2", len(resp.Items))
	}
	if resp.Items[0].ID != "msg-1" {
		t.Errorf("Items[0].ID = %q, want %q", resp.Items[0].ID, "msg-1")
	}
	if resp.Items[0].Message != "Hello" {
		t.Errorf("Items[0].Message = %q, want %q", resp.Items[0].Message, "Hello")
	}
	if resp.Items[1].ParentMessageID == nil || *resp.Items[1].ParentMessageID != "msg-1" {
		t.Errorf("Items[1].ParentMessageID = %v, want msg-1", resp.Items[1].ParentMessageID)
	}
	if resp.Items[1].AgentID == nil || *resp.Items[1].AgentID != "agent-1" {
		t.Errorf("Items[1].AgentID = %v, want agent-1", resp.Items[1].AgentID)
	}
}

func ptr(s string) *string { return &s }

// The human author of a row reaches /v1 as accountId (E8): message_author
// alone could not tell two users apart.
func TestExecute_CarriesAccountID(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		ListMessagesFn: func(context.Context, string, int, int) ([]ticket.Message, int, error) {
			return []ticket.Message{
				{ID: "u", Author: ticket.AuthorUser, AccountID: ptr("acct-7")},
				{ID: "a", Author: ticket.AuthorAgent},
			}, 2, nil
		},
	}
	resp, err := listmessages.NewUseCase(tickets, nil).Execute(context.Background(), listmessages.Command{ThreadID: "thread-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.Items[0].AccountID; got == nil || *got != "acct-7" {
		t.Fatalf("Items[0].AccountID = %v, want acct-7", got)
	}
	if resp.Items[1].AccountID != nil {
		t.Fatalf("Items[1].AccountID = %v, want nil", *resp.Items[1].AccountID)
	}
}

func TestExecute_RepoError(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		ListMessagesFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Message, int, error) {
			return nil, 0, errors.New("db error")
		},
	}

	uc := listmessages.NewUseCase(tickets, nil)
	_, err := uc.Execute(context.Background(), listmessages.Command{
		AccountID: "a-1",
		ThreadID:  "thread-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
