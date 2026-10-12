package list_test

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/organizations/resources/llmmodels/list"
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

func TestExecute_MergesCopyOverCatalog(t *testing.T) {
	r := &repo{policy: llmmodelpolicy.Policy{Models: []llmmodelpolicy.Model{{ID: "gemini/gemini-3.6-flash", Enabled: true}}}}
	resp, err := list.NewUseCase(r, catalog{}).Execute(context.Background(), list.Command{OrganizationID: "org-1"})
	if err != nil {
		t.Fatal(err)
	}
	c := resp.Catalog
	if !c.Customized || len(c.Models) != 2 || !c.Models[0].Enabled || c.Models[1].Enabled {
		t.Fatalf("catalog = %+v", c)
	}
}
