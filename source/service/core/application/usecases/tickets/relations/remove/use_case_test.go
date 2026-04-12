package remove_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	removerelation "naokiagents/service/core/application/usecases/tickets/relations/remove"
)

func TestExecute_HappyPath(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		RemoveRelationFn: func(_ context.Context, id string) error {
			if id != "rel-1" {
				t.Errorf("RelationID = %q, want %q", id, "rel-1")
			}
			return nil
		},
	}

	uc := removerelation.NewUseCase(tickets)
	_, err := uc.Execute(context.Background(), removerelation.Command{
		AccountID:  "a-1",
		RelationID: "rel-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestExecute_RepoError(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		RemoveRelationFn: func(_ context.Context, _ string) error {
			return errors.New("db error")
		},
	}

	uc := removerelation.NewUseCase(tickets)
	_, err := uc.Execute(context.Background(), removerelation.Command{
		AccountID:  "a-1",
		RelationID: "rel-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
