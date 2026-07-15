package list_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/application/usecases/tickets/resources/variableoverlays/library/overlaystest"
	"naokiagents/service/core/application/usecases/tickets/resources/variableoverlays/list"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/variable"
)

func TestExecute_HappyPath(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id}, nil
		},
	}
	overlays := &overlaystest.FakeOverlays{
		ListFn: func(_ context.Context, _ string) ([]variable.Overlay, error) {
			return []variable.Overlay{{
				RepositoryID: "r", Name: "FOO", ValueTarget: variable.ValueTargetDevelopment, Value: "1",
			}}, nil
		},
	}
	uc := list.NewUseCase(tickets, overlays)
	resp, err := uc.Execute(context.Background(), list.Command{TicketID: "t"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Overlays) != 1 || resp.Overlays[0].Name != "FOO" || resp.Overlays[0].Value != "1" {
		t.Fatalf("resp = %+v", resp)
	}
}
