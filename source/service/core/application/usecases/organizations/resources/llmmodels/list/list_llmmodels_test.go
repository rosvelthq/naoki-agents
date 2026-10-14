package list_test

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/organizations/resources/llmmodels/list"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmcredential"
	"naokiagents/service/core/domain/llmmodelpolicy"
)

type repo struct {
	policy   llmmodelpolicy.Policy
	replaced *llmmodelpolicy.Policy
}

type credentialRepo struct{ credential *llmcredential.Credential }

func (r *credentialRepo) List(context.Context, string) ([]llmcredential.Credential, error) {
	if r.credential == nil {
		return nil, nil
	}
	return []llmcredential.Credential{*r.credential}, nil
}
func (*credentialRepo) Get(context.Context, string, string) (*llmcredential.Credential, error) {
	return nil, nil
}
func (r *credentialRepo) GetByProvider(context.Context, string, llmcredential.Provider) (*llmcredential.Credential, error) {
	return r.credential, nil
}
func (*credentialRepo) Upsert(context.Context, llmcredential.Credential) (llmcredential.Credential, error) {
	return llmcredential.Credential{}, nil
}
func (*credentialRepo) Delete(context.Context, string, string) error { return nil }
func (*credentialRepo) SetVerification(context.Context, string, string, llmcredential.Status, *time.Time, string) error {
	return nil
}
func (*credentialRepo) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }

func (r *repo) GetPolicy(context.Context, string) (llmmodelpolicy.Policy, error) {
	return r.policy, nil
}
func (r *repo) ReplacePolicy(_ context.Context, _ string, p llmmodelpolicy.Policy) error {
	r.replaced = &p
	return nil
}

func TestExecute_MergesCustomCredentialModels(t *testing.T) {
	credentials := &credentialRepo{credential: &llmcredential.Credential{Provider: llmcredential.ProviderOpenAICompatible, Models: []string{"org/Model-B"}}}
	resp, err := list.NewUseCase(&repo{}, catalog{}, credentials, nil).Execute(context.Background(), list.Command{OrganizationID: "org-1"})
	if err != nil {
		t.Fatal(err)
	}
	custom := resp.Catalog.Models[2]
	if custom.ID != "custom/org/Model-B" || custom.Model != "org/Model-B" || !custom.Enabled {
		t.Fatalf("custom model = %+v", custom)
	}
}

type catalog struct{}

func (catalog) ActiveModels(time.Time) []appvars.LLMModel {
	return []appvars.LLMModel{{Provider: "gemini", Model: "gemini-3.6-flash"}, {Provider: "openai", Model: "gpt-4o"}}
}

func TestExecute_MergesCopyOverCatalog(t *testing.T) {
	r := &repo{policy: llmmodelpolicy.Policy{Models: []llmmodelpolicy.Model{{ID: "gemini/gemini-3.6-flash", Enabled: true}}}}
	resp, err := list.NewUseCase(r, catalog{}, nil, providerAvailability{"gemini": true}).Execute(context.Background(), list.Command{OrganizationID: "org-1"})
	if err != nil {
		t.Fatal(err)
	}
	c := resp.Catalog
	if !c.Customized || len(c.Models) != 2 || !c.Models[0].Enabled || c.Models[1].Enabled {
		t.Fatalf("catalog = %+v", c)
	}
}

type providerAvailability map[string]bool

func (p providerAvailability) ProviderConfigured(provider string) bool { return p[provider] }

func TestExecute_MarksProviderAvailability(t *testing.T) {
	resp, err := list.NewUseCase(&repo{}, catalog{}, nil, providerAvailability{"gemini": true}).Execute(context.Background(), list.Command{OrganizationID: "org-1"})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Catalog.Models[0].Available || resp.Catalog.Models[1].Available {
		t.Fatalf("availability = %+v", resp.Catalog.Models)
	}
}
