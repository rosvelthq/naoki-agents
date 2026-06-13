package delete_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/projects/resources/secrets/delete"
	"naokiagents/service/core/application/usecases/projects/resources/secrets/library/secretstest"
)

func TestExecute_HappyPath(t *testing.T) {
	var got string
	vault := &secretstest.FakeVault{
		DeleteFn: func(_ context.Context, _, name string) error { got = name; return nil },
	}
	uc := delete.NewUseCase(&secretstest.FakeProjects{}, vault)

	if _, err := uc.Execute(context.Background(), delete.Command{
		OrganizationID: "o", ProjectID: "p", Name: "GH_TOKEN",
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "GH_TOKEN" {
		t.Fatalf("Delete name = %q, want GH_TOKEN", got)
	}
}
