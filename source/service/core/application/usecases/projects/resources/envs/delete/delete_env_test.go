package delete_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/projects/resources/envs/delete"
	"naokiagents/service/core/application/usecases/projects/resources/envs/library/envstest"
)

func TestExecute_HappyPath(t *testing.T) {
	var calls []string
	envs := &envstest.FakeEnvs{
		DeleteFn: func(_ context.Context, _, name string) error {
			calls = append(calls, name)
			return nil
		},
	}
	uc := delete.NewUseCase(&envstest.FakeProjects{}, envs)

	if _, err := uc.Execute(context.Background(), delete.Command{
		OrganizationID: "o", ProjectID: "p", Name: "FOO",
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(calls) != 1 || calls[0] != "FOO" {
		t.Fatalf("delete calls = %v", calls)
	}
}
