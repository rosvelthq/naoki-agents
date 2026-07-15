package setvaluetarget_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/application/usecases/tickets/capabilities/runtimevars/setvaluetarget"
	"naokiagents/service/core/domain/ticket"
)

func TestExecute_HappyPath(t *testing.T) {
	var updated ticket.Ticket
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, ActiveValueTarget: "development"}, nil
		},
		UpdateFn: func(_ context.Context, tk ticket.Ticket) error {
			updated = tk
			return nil
		},
	}
	uc := setvaluetarget.NewUseCase(tickets)
	resp, err := uc.Execute(context.Background(), setvaluetarget.Command{TicketID: "t", ValueTarget: "preview"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ValueTarget != "preview" || updated.ActiveValueTarget != "preview" {
		t.Fatalf("resp=%+v updated=%+v", resp, updated)
	}
}
