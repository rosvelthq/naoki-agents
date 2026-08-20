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
			return &ticket.Thread{ID: id, TicketID: "ticket-1", Type: ticket.ThreadDiscussion}, nil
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
			if m.ParentMessageID != nil {
				t.Errorf("ParentMessageID = %v, want nil", m.ParentMessageID)
			}
			return "msg-1", time.Date(2026, 5, 26, 12, 0, 0, 0, time.UTC), nil
		},
	}

	uc := createmessage.NewUseCase(tickets, broadcastutil.NoopBroadcast, nil)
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

func TestExecute_Reply_OneLevel(t *testing.T) {
	parentID := "msg-parent"
	tickets := &testutil.MockTicketRepository{
		GetThreadByIDFn: func(_ context.Context, id string) (*ticket.Thread, error) {
			return &ticket.Thread{ID: id, TicketID: "ticket-1", Type: ticket.ThreadDiscussion}, nil
		},
		GetMessageByIDFn: func(_ context.Context, id string) (*ticket.Message, error) {
			if id != parentID {
				t.Fatalf("GetMessageByID id = %q, want %q", id, parentID)
			}
			return &ticket.Message{ID: parentID, ThreadID: "thread-1"}, nil
		},
		CreateMessageFn: func(_ context.Context, m ticket.Message) (string, time.Time, error) {
			if m.ParentMessageID == nil || *m.ParentMessageID != parentID {
				t.Fatalf("ParentMessageID = %v, want %q", m.ParentMessageID, parentID)
			}
			return "msg-reply", time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC), nil
		},
	}

	uc := createmessage.NewUseCase(tickets, broadcastutil.NoopBroadcast, nil)
	resp, err := uc.Execute(context.Background(), createmessage.Command{
		AccountID:       "a-1",
		ThreadID:        "thread-1",
		Message:         "reply",
		ParentMessageID: &parentID,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "msg-reply" {
		t.Errorf("ID = %q, want %q", resp.ID, "msg-reply")
	}
}

func TestExecute_ReplyOfReply_Rejected(t *testing.T) {
	parentID := "msg-reply"
	grandparent := "msg-top"
	tickets := &testutil.MockTicketRepository{
		GetThreadByIDFn: func(_ context.Context, id string) (*ticket.Thread, error) {
			return &ticket.Thread{ID: id, TicketID: "ticket-1", Type: ticket.ThreadDiscussion}, nil
		},
		GetMessageByIDFn: func(_ context.Context, id string) (*ticket.Message, error) {
			return &ticket.Message{ID: id, ThreadID: "thread-1", ParentMessageID: &grandparent}, nil
		},
		CreateMessageFn: func(_ context.Context, _ ticket.Message) (string, time.Time, error) {
			t.Fatal("CreateMessage must not be called")
			return "", time.Time{}, nil
		},
	}

	uc := createmessage.NewUseCase(tickets, broadcastutil.NoopBroadcast, nil)
	_, err := uc.Execute(context.Background(), createmessage.Command{
		AccountID:       "a-1",
		ThreadID:        "thread-1",
		Message:         "nested",
		ParentMessageID: &parentID,
	})
	if !errors.Is(err, ticket.ErrNestedReply) {
		t.Fatalf("err = %v, want ErrNestedReply", err)
	}
}

func TestExecute_EmptyParentMessageID_TreatedAsTopLevel(t *testing.T) {
	empty := ""
	tickets := &testutil.MockTicketRepository{
		GetThreadByIDFn: func(_ context.Context, id string) (*ticket.Thread, error) {
			return &ticket.Thread{ID: id, TicketID: "ticket-1", Type: ticket.ThreadDiscussion}, nil
		},
		GetMessageByIDFn: func(_ context.Context, _ string) (*ticket.Message, error) {
			t.Fatal("GetMessageByID must not be called for empty parent")
			return nil, nil
		},
		CreateMessageFn: func(_ context.Context, m ticket.Message) (string, time.Time, error) {
			if m.ParentMessageID != nil {
				t.Fatalf("ParentMessageID = %v, want nil", m.ParentMessageID)
			}
			return "msg-1", time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC), nil
		},
	}

	uc := createmessage.NewUseCase(tickets, broadcastutil.NoopBroadcast, nil)
	resp, err := uc.Execute(context.Background(), createmessage.Command{
		AccountID:       "a-1",
		ThreadID:        "thread-1",
		Message:         "top",
		ParentMessageID: &empty,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "msg-1" {
		t.Errorf("ID = %q, want %q", resp.ID, "msg-1")
	}
}

func TestExecute_ReplyCrossThread_Rejected(t *testing.T) {
	parentID := "msg-other"
	tickets := &testutil.MockTicketRepository{
		GetThreadByIDFn: func(_ context.Context, id string) (*ticket.Thread, error) {
			return &ticket.Thread{ID: id, TicketID: "ticket-1", Type: ticket.ThreadDiscussion}, nil
		},
		GetMessageByIDFn: func(_ context.Context, id string) (*ticket.Message, error) {
			return &ticket.Message{ID: id, ThreadID: "thread-other"}, nil
		},
		CreateMessageFn: func(_ context.Context, _ ticket.Message) (string, time.Time, error) {
			t.Fatal("CreateMessage must not be called")
			return "", time.Time{}, nil
		},
	}

	uc := createmessage.NewUseCase(tickets, broadcastutil.NoopBroadcast, nil)
	_, err := uc.Execute(context.Background(), createmessage.Command{
		AccountID:       "a-1",
		ThreadID:        "thread-1",
		Message:         "cross",
		ParentMessageID: &parentID,
	})
	if !errors.Is(err, ticket.ErrParentThreadMismatch) {
		t.Fatalf("err = %v, want ErrParentThreadMismatch", err)
	}
}

func TestExecute_ParentMissing_NotFound(t *testing.T) {
	parentID := "missing"
	tickets := &testutil.MockTicketRepository{
		GetThreadByIDFn: func(_ context.Context, id string) (*ticket.Thread, error) {
			return &ticket.Thread{ID: id, TicketID: "ticket-1", Type: ticket.ThreadDiscussion}, nil
		},
		GetMessageByIDFn: func(_ context.Context, _ string) (*ticket.Message, error) {
			return nil, nil
		},
	}

	uc := createmessage.NewUseCase(tickets, broadcastutil.NoopBroadcast, nil)
	_, err := uc.Execute(context.Background(), createmessage.Command{
		AccountID:       "a-1",
		ThreadID:        "thread-1",
		Message:         "orphan",
		ParentMessageID: &parentID,
	})
	if !errors.Is(err, ticket.ErrParentMessageNotFound) {
		t.Fatalf("err = %v, want ErrParentMessageNotFound", err)
	}
}

func TestExecute_HumanMessageOnChat_Rejected(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetThreadByIDFn: func(_ context.Context, id string) (*ticket.Thread, error) {
			return &ticket.Thread{ID: id, TicketID: "ticket-1", Type: ticket.ThreadChat}, nil
		},
		CreateMessageFn: func(_ context.Context, _ ticket.Message) (string, time.Time, error) {
			t.Fatal("CreateMessage must not be called")
			return "", time.Time{}, nil
		},
	}

	uc := createmessage.NewUseCase(tickets, broadcastutil.NoopBroadcast, nil)
	_, err := uc.Execute(context.Background(), createmessage.Command{
		AccountID: "a-1",
		ThreadID:  "thread-1",
		Message:   "hi",
	})
	if !errors.Is(err, ticket.ErrHumanMessageNotAllowed) {
		t.Fatalf("err = %v, want ErrHumanMessageNotAllowed", err)
	}
}

func TestExecute_HumanMessageOnSystem_Rejected(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetThreadByIDFn: func(_ context.Context, id string) (*ticket.Thread, error) {
			return &ticket.Thread{ID: id, TicketID: "ticket-1", Type: ticket.ThreadSystem}, nil
		},
	}

	uc := createmessage.NewUseCase(tickets, broadcastutil.NoopBroadcast, nil)
	_, err := uc.Execute(context.Background(), createmessage.Command{
		AccountID: "a-1",
		ThreadID:  "thread-1",
		Message:   "hi",
	})
	if !errors.Is(err, ticket.ErrHumanMessageNotAllowed) {
		t.Fatalf("err = %v, want ErrHumanMessageNotAllowed", err)
	}
}

func TestExecute_RepoError(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetThreadByIDFn: func(_ context.Context, id string) (*ticket.Thread, error) {
			return &ticket.Thread{ID: id, TicketID: "ticket-1", Type: ticket.ThreadDiscussion}, nil
		},
		CreateMessageFn: func(_ context.Context, _ ticket.Message) (string, time.Time, error) {
			return "", time.Time{}, errors.New("db error")
		},
	}

	uc := createmessage.NewUseCase(tickets, broadcastutil.NoopBroadcast, nil)
	_, err := uc.Execute(context.Background(), createmessage.Command{
		AccountID: "a-1",
		ThreadID:  "thread-1",
		Message:   "Hello world",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
