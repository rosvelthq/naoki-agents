package create_test

import (
	"context"
	"errors"
	"testing"
	"time"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/usecases/testutil"
	createmessage "naokiagents/service/core/application/usecases/tickets/resources/messages/create"
	"naokiagents/service/core/domain/ticket"
)

func TestExecute_HappyPath(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetThreadByIDFn: func(_ context.Context, id string) (*ticket.Thread, error) {
			return &ticket.Thread{ID: id, TicketID: "ticket-1"}, nil
		},
		CreateMessageFn: func(_ context.Context, m ticket.Message) (string, time.Time, error) {
			if m.ThreadID != "thread-1" {
				t.Errorf("ThreadID = %q, want %q", m.ThreadID, "thread-1")
			}
			if m.Message != "Hello world" {
				t.Errorf("Message = %q, want %q", m.Message, "Hello world")
			}
			if m.Author != ticket.AuthorUser {
				t.Errorf("Author = %q, want %q", m.Author, ticket.AuthorUser)
			}
			return "msg-1", time.Date(2026, 5, 26, 12, 0, 0, 0, time.UTC), nil
		},
	}

	uc := createmessage.NewUseCase(tickets, broadcastutil.NoopBroadcast)
	resp, err := uc.Execute(context.Background(), createmessage.Command{
		AccountID: "a-1",
		ThreadID:  "thread-1",
		Message:   "Hello world",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "msg-1" {
		t.Errorf("ID = %q, want %q", resp.ID, "msg-1")
	}
}

func TestExecute_RepoError(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		CreateMessageFn: func(_ context.Context, _ ticket.Message) (string, time.Time, error) {
			return "", time.Time{}, errors.New("db error")
		},
	}

	uc := createmessage.NewUseCase(tickets, broadcastutil.NoopBroadcast)
	_, err := uc.Execute(context.Background(), createmessage.Command{
		AccountID: "a-1",
		ThreadID:  "thread-1",
		Message:   "Hello world",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
