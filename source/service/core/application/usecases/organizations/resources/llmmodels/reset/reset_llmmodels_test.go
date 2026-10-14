package reset_test

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/organizations/resources/llmmodels/reset"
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

func TestExecute_ResetEnablesCustomCredentialModels(t *testing.T) {
	credentials := &credentialRepo{credential: &llmcredential.Credential{Provider: llmcredential.ProviderOpenAICompatible, Models: []string{"org/Model-B"}}}
	resp, err := reset.NewUseCase(&repo{}, catalog{}, credentials, nil).Execute(context.Background(), reset.Command{OrganizationID: "org-1"})
	if err != nil {
		t.Fatal(err)
	}
	custom := resp.Catalog.Models[2]
	if custom.ID != "custom/org/Model-B" || !custom.Enabled || resp.Catalog.Customized {
		t.Fatalf("catalog = %+v", resp.Catalog)
	}
}

type catalog struct{}

func (catalog) ActiveModels(time.Time) []appvars.LLMModel {
	return []appvars.LLMModel{{Provider: "gemini", Model: "gemini-3.6-flash"}, {Provider: "openai", Model: "gpt-4o"}}
}

func TestExecute_DropsCopy(t *testing.T) {
	r := &repo{}
	resp, err := reset.NewUseCase(r, catalog{}, nil, nil).Execute(context.Background(), reset.Command{OrganizationID: "org-1"})
	if err != nil {
		t.Fatal(err)
	}
	if r.replaced == nil || r.replaced.Configured() {
		t.Fatalf("replaced with %+v, want an empty policy", r.replaced)
	}
	if resp.Catalog.Customized || !resp.Catalog.Models[0].Enabled || !resp.Catalog.Models[1].Enabled {
		t.Fatalf("catalog = %+v", resp.Catalog)
	}
}
