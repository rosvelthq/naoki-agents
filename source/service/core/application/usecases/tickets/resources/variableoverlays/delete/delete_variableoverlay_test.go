package delete_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/application/usecases/tickets/resources/variableoverlays/delete"
	"naokiagents/service/core/application/usecases/tickets/resources/variableoverlays/library/overlaystest"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/variable"
)

func TestExecute_HappyPath(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id}, nil
		},
	}
	called := false
	overlays := &overlaystest.FakeOverlays{
		DeleteFn: func(_ context.Context, ticketID, repositoryID, name string, target variable.ValueTarget) error {
			called = true
			if ticketID != "t" || repositoryID != "r" || name != "FOO" || target != variable.ValueTargetDevelopment {
				t.Fatalf("unexpected args")
			}
			return nil
		},
	}
	uc := delete.NewUseCase(tickets, overlays)
	if _, err := uc.Execute(context.Background(), delete.Command{
		TicketID: "t", RepositoryID: "r", Name: "FOO", ValueTarget: "development",
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatal("delete not called")
	}
}
