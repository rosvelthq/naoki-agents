package start_test

import (
	"context"
	"testing"

	start "naokiagents/service/core/application/usecases/organizations/capabilities/supabaseconnections/start"
	"naokiagents/service/core/ports/output"
)

type recordingRepository struct {
	output.SupabaseIntegrationRepository
	input output.SupabaseOAuthStateInput
}

func (r *recordingRepository) CreateOAuthState(_ context.Context, input output.SupabaseOAuthStateInput) error {
	r.input = input
	return nil
}

type authorizeClient struct {
	output.SupabaseManagementClient
}

func (*authorizeClient) AuthorizeURL(_, _ string) string { return "https://api.supabase.com/authorize" }

func TestExecuteSeparatesVerifierEncryptionKeyFromKeyID(t *testing.T) {
	repository := &recordingRepository{}
	useCase := start.NewUseCase(repository, &authorizeClient{}, "encryption-material", "key-v1")

	_, err := useCase.Execute(context.Background(), start.Command{
		OrganizationID: "org-1",
		AccountID:      "account-1",
		DisplayName:    "Supabase",
	})
	if err != nil {
		t.Fatal(err)
	}
	if repository.input.VerifierEncryptionKey != "encryption-material" {
		t.Fatalf("encryption key = %q", repository.input.VerifierEncryptionKey)
	}
	if repository.input.VerifierKeyID != "key-v1" {
		t.Fatalf("key id = %q", repository.input.VerifierKeyID)
	}
}
