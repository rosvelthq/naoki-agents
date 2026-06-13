package list_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/projects/resources/secrets/library/secretstest"
	"naokiagents/service/core/application/usecases/projects/resources/secrets/list"
	"naokiagents/service/core/domain/projectenv"
)

func TestExecute_HappyPath(t *testing.T) {
	vault := &secretstest.FakeVault{
		ListFn: func(_ context.Context, _ string) ([]projectenv.SecretMetadata, error) {
			return []projectenv.SecretMetadata{
				{Name: "B_KEY", Reference: "secret://b", KeyID: "k1"},
				{Name: "A_KEY", Reference: "secret://a", KeyID: "k1"},
			}, nil
		},
	}
	uc := list.NewUseCase(&secretstest.FakeProjects{}, vault)

	resp, err := uc.Execute(context.Background(), list.Command{OrganizationID: "o", ProjectID: "p"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Secrets) != 2 || resp.Secrets[0].Name != "A_KEY" {
		t.Fatalf("expected sorted by name, got %+v", resp.Secrets)
	}
}
