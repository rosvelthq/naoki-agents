package update_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/organizations/resources/llmmodels/update"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmmodelpolicy"
)

type repo struct{ saved *llmmodelpolicy.Policy }

func (r *repo) GetPolicy(context.Context, string) (llmmodelpolicy.Policy, error) {
	return llmmodelpolicy.Policy{}, nil
}
func (r *repo) ReplacePolicy(_ context.Context, _ string, p llmmodelpolicy.Policy) error {
	r.saved = &p
	return nil
}

type catalog struct{}

func (catalog) ActiveModels(time.Time) []appvars.LLMModel {
	return []appvars.LLMModel{{Provider: "gemini", Model: "gemini-3.6-flash"}, {Provider: "openai", Model: "gpt-4o"}}
}

func TestExecute_SavesNormalizedCopy(t *testing.T) {
	r := &repo{}
	resp, err := update.NewUseCase(r, catalog{}).Execute(context.Background(), update.Command{
		OrganizationID: "org-1",
		Policy: llmmodelpolicy.Policy{
			Models:   []llmmodelpolicy.Model{{ID: " Gemini/gemini-3.6-flash ", DisplayName: " Fast ", Enabled: true}},
			Defaults: map[llmmodelpolicy.Purpose]string{llmmodelpolicy.PurposeChat: "GEMINI/gemini-3.6-flash"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if r.saved == nil || r.saved.Models[0].ID != "gemini/gemini-3.6-flash" || r.saved.Models[0].DisplayName != "Fast" ||
		r.saved.Defaults[llmmodelpolicy.PurposeChat] != "gemini/gemini-3.6-flash" {
		t.Fatalf("saved = %+v", r.saved)
	}
	if resp.Catalog.Models[1].Enabled {
		t.Fatal("a model left out of the copy must be disabled")
	}
}

func TestExecute_RejectsUnknownOrEmpty(t *testing.T) {
	for _, p := range []llmmodelpolicy.Policy{
		{},
		{Models: []llmmodelpolicy.Model{{ID: "made/up", Enabled: true}}},
	} {
		r := &repo{}
		_, err := update.NewUseCase(r, catalog{}).Execute(context.Background(), update.Command{OrganizationID: "org-1", Policy: p})
		if !errors.Is(err, llmmodelpolicy.ErrInvalid) || r.saved != nil {
			t.Fatalf("policy %+v: err = %v, saved = %v", p, err, r.saved)
		}
	}
}
