package delete_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	deletethread "naokiagents/service/core/application/usecases/tickets/resources/threads/delete"
	"naokiagents/service/core/domain/ticket"
)

func TestExecute_DeletesNonSystemThread(t *testing.T) {
	var deleted string
	tickets := &testutil.MockTicketRepository{
		GetThreadByIDFn: func(_ context.Context, id string) (*ticket.Thread, error) {
			return &ticket.Thread{ID: id, Type: ticket.ThreadDiscussion}, nil
		},
		DeleteThreadFn: func(_ context.Context, id string) error {
			deleted = id
			return nil
		},
	}

	uc := deletethread.NewUseCase(tickets)
	if _, err := uc.Execute(context.Background(), deletethread.Command{ThreadID: "th-1"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if deleted != "th-1" {
		t.Fatalf("deleted = %q, want th-1", deleted)
	}
}

func TestExecute_RefusesSystemThread(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetThreadByIDFn: func(_ context.Context, id string) (*ticket.Thread, error) {
			return &ticket.Thread{ID: id, Type: ticket.ThreadSystem}, nil
		},
		DeleteThreadFn: func(context.Context, string) error {
			t.Fatal("must not delete the SYSTEM thread")
			return nil
		},
	}

	uc := deletethread.NewUseCase(tickets)
	if _, err := uc.Execute(context.Background(), deletethread.Command{ThreadID: "th-sys"}); err == nil {
		t.Fatal("expected error deleting SYSTEM thread")
	}
}

func TestExecute_NotFound(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetThreadByIDFn: func(context.Context, string) (*ticket.Thread, error) { return nil, nil },
	}
	uc := deletethread.NewUseCase(tickets)
	if _, err := uc.Execute(context.Background(), deletethread.Command{ThreadID: "missing"}); err == nil {
		t.Fatal("expected not-found error")
	}
}
