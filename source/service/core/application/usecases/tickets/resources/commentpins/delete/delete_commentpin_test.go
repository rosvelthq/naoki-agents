package delete_test

import (
	"context"
	"testing"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/usecases/testutil"
	deletepin "naokiagents/service/core/application/usecases/tickets/resources/commentpins/delete"
	"naokiagents/service/core/domain/commentpin"
)

func TestExecute_DeletesPin(t *testing.T) {
	var deleted string
	tickets := &testutil.MockTicketRepository{
		GetCommentPinByIDFn: func(_ context.Context, id string) (*commentpin.Pin, error) {
			return &commentpin.Pin{ID: id, TicketID: "ticket-1"}, nil
		},
		DeleteCommentPinFn: func(_ context.Context, id string) error {
			deleted = id
			return nil
		},
	}

	uc := deletepin.NewUseCase(tickets, broadcastutil.NoopBroadcast)
	if _, err := uc.Execute(context.Background(), deletepin.Command{PinID: "pin-1"}); err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if deleted != "pin-1" {
		t.Fatalf("deleted = %q, want pin-1", deleted)
	}
}

func TestExecute_RequiresPinID(t *testing.T) {
	uc := deletepin.NewUseCase(&testutil.MockTicketRepository{}, broadcastutil.NoopBroadcast)
	if _, err := uc.Execute(context.Background(), deletepin.Command{}); err == nil {
		t.Fatal("expected error for missing pin id")
	}
}
