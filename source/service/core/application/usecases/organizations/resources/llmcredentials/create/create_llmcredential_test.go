package create_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	create "naokiagents/service/core/application/usecases/organizations/resources/llmcredentials/create"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/llmcredential"
)

type repo struct{ stored llmcredential.Credential }

func (*repo) List(context.Context, string) ([]llmcredential.Credential, error)       { return nil, nil }
func (*repo) Get(context.Context, string, string) (*llmcredential.Credential, error) { return nil, nil }
func (*repo) GetByProvider(context.Context, string, llmcredential.Provider) (*llmcredential.Credential, error) {
	return nil, nil
}
func (r *repo) Upsert(_ context.Context, c llmcredential.Credential) (llmcredential.Credential, error) {
	c.ID = "cred-1"
	r.stored = c
	return c, nil
}
func (*repo) Delete(context.Context, string, string) error { return nil }
func (*repo) SetVerification(context.Context, string, string, llmcredential.Status, *time.Time, string) error {
	return nil
}
func (*repo) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }

type keys struct{ plaintext []byte }

func (k *keys) Seal(_ context.Context, _ string, plaintext []byte) ([]byte, error) {
	k.plaintext = append([]byte(nil), plaintext...)
	return append([]byte("sealed:"), plaintext...), nil
}
func (*keys) Open(context.Context, string, []byte) ([]byte, error) { return nil, nil }

type entitlements struct{ err error }

func (e entitlements) Check(context.Context, interfaces.EntitlementCheck) error { return e.err }
func (entitlements) Snapshot(context.Context, string) (interfaces.EntitlementsSnapshot, error) {
	return interfaces.EntitlementsSnapshot{}, nil
}
func (entitlements) CheckWithinQuota(context.Context, string) error { return nil }

func TestExecute_EntitlementLimitZero(t *testing.T) {
	limit := billing.LimitReached(billing.FeatureCustomLLMKeys, 0, 0)
	uc := create.NewUseCase(&repo{}, &keys{}, entitlements{err: limit})
	_, err := uc.Execute(context.Background(), create.Command{OrganizationID: "org-1", Provider: llmcredential.ProviderOpenAI, Label: "team", APIKey: "sk-secret"})
	var reached *billing.ErrLimitReached
	if !errors.As(err, &reached) {
		t.Fatalf("err=%v", err)
	}
}

func TestExecute_StoresOnlySealedSecretAndReturnsLast4(t *testing.T) {
	repository, keyService := &repo{}, &keys{}
	uc := create.NewUseCase(repository, keyService, entitlements{})
	response, err := uc.Execute(context.Background(), create.Command{OrganizationID: "org-1", Provider: llmcredential.ProviderOpenAI, Label: "team", APIKey: "sk-super-secret"})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(repository.stored.SealedSecret, []byte("sk-super-secret")) || !bytes.HasPrefix(repository.stored.SealedSecret, []byte("sealed:")) {
		t.Fatalf("stored secret was not sealed: %q", repository.stored.SealedSecret)
	}
	if string(keyService.plaintext) != "sk-super-secret" || response.Credential.Last4 != "cret" {
		t.Fatalf("plaintext=%q response=%+v", keyService.plaintext, response.Credential)
	}
}

func TestExecute_RejectsEndpointConfigForNonCustomProvider(t *testing.T) {
	repository := &repo{}
	uc := create.NewUseCase(repository, &keys{}, entitlements{})
	_, err := uc.Execute(context.Background(), create.Command{OrganizationID: "org-1", Provider: llmcredential.ProviderOpenAI, Label: "team", APIKey: "sk-secret", BaseURL: "http://169.254.169.254"})
	if !errors.Is(err, llmcredential.ErrInvalid) || repository.stored.ID != "" {
		t.Fatalf("err=%v stored=%+v", err, repository.stored)
	}
}

func TestExecute_StoresCustomEndpointConfig(t *testing.T) {
	repository := &repo{}
	uc := create.NewUseCase(repository, &keys{}, entitlements{})
	response, err := uc.Execute(context.Background(), create.Command{
		OrganizationID: "org-1", Provider: llmcredential.ProviderOpenAICompatible, Label: "team", APIKey: "sk-secret",
		BaseURL: "https://models.example/v1/", Models: []string{"Model-A", "org/Model-B"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.Credential.BaseURL != "https://models.example/v1" || len(repository.stored.Models) != 2 || repository.stored.Models[1] != "org/Model-B" {
		t.Fatalf("credential = %+v", repository.stored)
	}
}

func TestExecute_RefusesBadEndpointBeforeSealing(t *testing.T) {
	sealer := &keys{}
	uc := create.NewUseCase(&repo{}, sealer, entitlements{})
	_, err := uc.Execute(context.Background(), create.Command{OrganizationID: "org-1", Provider: llmcredential.ProviderOpenAICompatible, Label: "team", APIKey: "sk-secret", BaseURL: "https://u:p@models.example/v1", Models: []string{"m"}})
	if !errors.Is(err, llmcredential.ErrInvalid) || sealer.plaintext != nil {
		t.Fatalf("err=%v sealed=%v", err, sealer.plaintext != nil)
	}
}
