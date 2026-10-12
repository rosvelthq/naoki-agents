package modelpolicy_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/services/llmmodels/modelpolicy"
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
	svc := modelpolicy.NewService(r)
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
	got, err := modelpolicy.NewService(r).Resolve(context.Background(), "", llmmodelpolicy.PurposeChat, "openai/gpt-4o")
	if err != nil || got != "openai/gpt-4o" || len(r.orgs) != 0 {
		t.Fatalf("Resolve = %q, %v (lookups %v)", got, err, r.orgs)
	}
}
