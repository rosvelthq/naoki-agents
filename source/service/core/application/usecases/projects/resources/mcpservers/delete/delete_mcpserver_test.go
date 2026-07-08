package delete_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/projects/resources/mcpservers/delete"
	"naokiagents/service/core/application/usecases/projects/resources/mcpservers/library/mcpserverstest"
)

func TestExecute_DeletesByName(t *testing.T) {
	var deletedName string
	repo := &mcpserverstest.FakeRepo{
		DeleteFn: func(_ context.Context, name string) error { deletedName = name; return nil },
	}
	uc := delete.NewUseCase(repo)

	if _, err := uc.Execute(context.Background(), delete.Command{Name: "my-api"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if deletedName != "my-api" {
		t.Fatalf("deleted %q, want my-api", deletedName)
	}
}

func TestExecute_RequiresName(t *testing.T) {
	uc := delete.NewUseCase(&mcpserverstest.FakeRepo{})
	if _, err := uc.Execute(context.Background(), delete.Command{}); err == nil {
		t.Fatal("expected error for empty name")
	}
}
