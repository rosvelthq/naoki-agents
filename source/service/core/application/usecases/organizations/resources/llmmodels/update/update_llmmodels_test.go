package update_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/organizations/resources/llmmodels/update"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmcredential"
	"naokiagents/service/core/domain/llmmodelpolicy"
)

type repo struct{ saved *llmmodelpolicy.Policy }

func (r *repo) GetPolicy(context.Context, string) (llmmodelpolicy.Policy, error) {
	return llmmodelpolicy.Policy{}, nil
}

type credentialRepo struct{ credential *llmcredential.Credential }

func (*credentialRepo) List(context.Context, string) ([]llmcredential.Credential, error) {
	return nil, nil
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
func (r *repo) ReplacePolicy(_ context.Context, _ string, p llmmodelpolicy.Policy) error {
	r.saved = &p
	return nil
}

func TestExecute_AcceptsOpaqueCustomModel(t *testing.T) {
	r := &repo{}
	credentials := &credentialRepo{credential: &llmcredential.Credential{Models: []string{"org/Model-B"}}}
	resp, err := update.NewUseCase(r, catalog{}, credentials).Execute(context.Background(), update.Command{OrganizationID: "org-1", Policy: llmmodelpolicy.Policy{Models: []llmmodelpolicy.Model{{ID: "custom/org/Model-B", Enabled: true}}}})
	if err != nil {
		t.Fatal(err)
	}
	if r.saved.Models[0].ID != "custom/org/Model-B" || resp.Catalog.Models[2].ID != "custom/org/Model-B" || !resp.Catalog.Models[2].Enabled {
		t.Fatalf("saved=%+v catalog=%+v", r.saved, resp.Catalog)
	}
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
