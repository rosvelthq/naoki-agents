package modelpolicy_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/services/llmmodels/modelpolicy"
	"naokiagents/service/core/domain/llmcredential"
	"naokiagents/service/core/domain/llmmodelpolicy"
	"naokiagents/service/core/ports/input"
)

type repo struct {
	policy llmmodelpolicy.Policy
	orgs   []string
}

func (r *repo) GetPolicy(_ context.Context, orgID string) (llmmodelpolicy.Policy, error) {
	r.orgs = append(r.orgs, orgID)
	return r.policy, nil
}
func (r *repo) ReplacePolicy(context.Context, string, llmmodelpolicy.Policy) error { return nil }

func TestResolve_UsesOrganizationFromContext(t *testing.T) {
	r := &repo{policy: llmmodelpolicy.Policy{Models: []llmmodelpolicy.Model{{ID: "gemini/gemini-3.6-flash", Enabled: true}}}}
	svc := modelpolicy.NewService(r, nil)
	ctx := input.WithContextOrganizationID(context.Background(), "org-1")

	if _, err := svc.Resolve(ctx, "openai/gpt-4o", llmmodelpolicy.PurposeChat, ""); !errors.Is(err, llmmodelpolicy.ErrModelNotEnabled) {
		t.Fatalf("err = %v, want ErrModelNotEnabled", err)
	}
	got, err := svc.Resolve(ctx, "", llmmodelpolicy.PurposeChat, "openai/gpt-4o")
	if err != nil || got != "gemini/gemini-3.6-flash" {
		t.Fatalf("Resolve = %q, %v", got, err)
	}
	if len(r.orgs) != 2 || r.orgs[0] != "org-1" {
		t.Fatalf("policy lookups = %v", r.orgs)
	}
}

func TestResolve_NoOrganizationSkipsLookup(t *testing.T) {
	r := &repo{}
	got, err := modelpolicy.NewService(r, nil).Resolve(context.Background(), "", llmmodelpolicy.PurposeChat, "openai/gpt-4o")
	if err != nil || got != "openai/gpt-4o" || len(r.orgs) != 0 {
		t.Fatalf("Resolve = %q, %v (lookups %v)", got, err, r.orgs)
	}
}

type credentials struct{ models []string }

func (c credentials) List(context.Context, string) ([]llmcredential.Credential, error) {
	return nil, nil
}
func (c credentials) Get(context.Context, string, string) (*llmcredential.Credential, error) {
	return nil, nil
}
func (c credentials) GetByProvider(_ context.Context, _ string, provider llmcredential.Provider) (*llmcredential.Credential, error) {
	if provider != llmcredential.ProviderOpenAICompatible || c.models == nil {
		return nil, nil
	}
	return &llmcredential.Credential{Provider: provider, Models: c.models}, nil
}
func (credentials) Upsert(context.Context, llmcredential.Credential) (llmcredential.Credential, error) {
	return llmcredential.Credential{}, nil
}
func (credentials) Delete(context.Context, string, string) error { return nil }
func (credentials) SetVerification(context.Context, string, string, llmcredential.Status, *time.Time, string) error {
	return nil
}
func (credentials) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }

func TestResolve_CustomModelOnlyWhileTheKeyDeclaresIt(t *testing.T) {
	ctx := input.WithContextOrganizationID(context.Background(), "org-1")
	declared := modelpolicy.NewService(&repo{}, credentials{models: []string{"deepseek-v4-flash"}})
	if got, err := declared.Resolve(ctx, "custom/deepseek-v4-flash", llmmodelpolicy.PurposeChat, ""); err != nil || got != "custom/deepseek-v4-flash" {
		t.Fatalf("declared: %q, %v", got, err)
	}
	if _, err := declared.Resolve(ctx, "custom/not-declared", llmmodelpolicy.PurposeChat, ""); !errors.Is(err, llmmodelpolicy.ErrModelNotEnabled) {
		t.Fatalf("undeclared: %v", err)
	}
	if _, err := modelpolicy.NewService(&repo{}, credentials{}).Resolve(ctx, "custom/deepseek-v4-flash", llmmodelpolicy.PurposeChat, ""); !errors.Is(err, llmmodelpolicy.ErrModelNotEnabled) {
		t.Fatalf("no key: %v", err)
	}
}
