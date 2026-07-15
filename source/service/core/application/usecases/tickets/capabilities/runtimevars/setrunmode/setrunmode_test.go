package setrunmode_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/application/usecases/tickets/capabilities/runtimevars/setrunmode"
	"naokiagents/service/core/domain/ticket"
)

func TestExecute_HappyPath(t *testing.T) {
	var updated ticket.Ticket
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, ActiveRunMode: "run"}, nil
		},
		UpdateFn: func(_ context.Context, tk ticket.Ticket) error {
			updated = tk
			return nil
		},
	}
	uc := setrunmode.NewUseCase(tickets)
	resp, err := uc.Execute(context.Background(), setrunmode.Command{TicketID: "t", RunMode: "build_start"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.RunMode != "build_start" || updated.ActiveRunMode != "build_start" {
		t.Fatalf("resp=%+v updated=%+v", resp, updated)
	}
}
