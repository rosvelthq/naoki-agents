package list_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/organizations/resources/llmcredentials/list"
	"naokiagents/service/core/domain/llmcredential"
)

type repo struct{ credential llmcredential.Credential }

func (r repo) List(context.Context, string) ([]llmcredential.Credential, error) {
	return []llmcredential.Credential{r.credential}, nil
}
func (repo) Get(context.Context, string, string) (*llmcredential.Credential, error) { return nil, nil }
func (repo) GetByProvider(context.Context, string, llmcredential.Provider) (*llmcredential.Credential, error) {
	return nil, nil
}
func (repo) Upsert(context.Context, llmcredential.Credential) (llmcredential.Credential, error) {
	return llmcredential.Credential{}, nil
}
func (repo) Delete(context.Context, string, string) error { return nil }
func (repo) SetVerification(context.Context, string, string, llmcredential.Status, *time.Time, string) error {
	return nil
}
func (repo) CountByOrganization(context.Context, string) (int64, error) { return 1, nil }

type keys struct{}

func (keys) Seal(context.Context, string, []byte) ([]byte, error) { return nil, nil }
func (keys) Open(context.Context, string, []byte) ([]byte, error) { return nil, nil }

func TestExecute_NeverLeaksSealedSecret(t *testing.T) {
	uc := list.NewUseCase(repo{credential: llmcredential.Credential{ID: "cred-1", Provider: llmcredential.ProviderOpenAI, SecretLast4: "cret", SealedSecret: []byte("top-secret")}}, keys{})
	response, err := uc.Execute(context.Background(), list.Command{OrganizationID: "org-1"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "top-secret") {
		t.Fatalf("response leaked secret: %s", raw)
	}
}
