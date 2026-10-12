package reset_test

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/organizations/resources/llmmodels/reset"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmmodelpolicy"
)

type repo struct {
	policy   llmmodelpolicy.Policy
	replaced *llmmodelpolicy.Policy
}

func (r *repo) GetPolicy(context.Context, string) (llmmodelpolicy.Policy, error) { return r.policy, nil }
func (r *repo) ReplacePolicy(_ context.Context, _ string, p llmmodelpolicy.Policy) error {
	r.replaced = &p
	return nil
}

type catalog struct{}

func (catalog) ActiveModels(time.Time) []appvars.LLMModel {
	return []appvars.LLMModel{{Provider: "gemini", Model: "gemini-3.6-flash"}, {Provider: "openai", Model: "gpt-4o"}}
}

func TestExecute_DropsCopy(t *testing.T) {
	r := &repo{}
	resp, err := reset.NewUseCase(r, catalog{}).Execute(context.Background(), reset.Command{OrganizationID: "org-1"})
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
