package update_test

import (
	"context"
	"testing"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/usecases/testutil"
	update "naokiagents/service/core/application/usecases/tickets/resources/commentpins/update"
	"naokiagents/service/core/domain/commentpin"
)

func TestExecute_SetsResolved(t *testing.T) {
	var gotResolved bool
	tickets := &testutil.MockTicketRepository{
		GetCommentPinByIDFn: func(_ context.Context, id string) (*commentpin.Pin, error) {
			return &commentpin.Pin{ID: id, TicketID: "ticket-1"}, nil
		},
		SetCommentPinResolvedFn: func(_ context.Context, _ string, resolved bool) error {
			gotResolved = resolved
			return nil
		},
	}

	uc := update.NewUseCase(tickets, broadcastutil.NoopBroadcast)
	if _, err := uc.Execute(context.Background(), update.Command{PinID: "pin-1", Resolved: true}); err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if !gotResolved {
		t.Fatal("resolved not passed through")
	}
}

func TestExecute_MissingPin(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetCommentPinByIDFn: func(_ context.Context, _ string) (*commentpin.Pin, error) { return nil, nil },
	}
	uc := update.NewUseCase(tickets, broadcastutil.NoopBroadcast)
	if _, err := uc.Execute(context.Background(), update.Command{PinID: "pin-x"}); err == nil {
		t.Fatal("expected not found error")
	}
}
