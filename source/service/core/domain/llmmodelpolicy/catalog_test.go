package llmmodelpolicy

import (
	"testing"

	"naokiagents/service/core/domain/appvars"
)

func TestBuildCatalog(t *testing.T) {
	platform := []appvars.LLMModel{
		{Provider: "gemini", Model: "gemini-3.6-flash", SupportsVision: true},
		{Provider: "openai", Model: "gpt-5.6-terra"},
	}
	fresh := BuildCatalog(Policy{}, platform)
	if fresh.Customized || len(fresh.Models) != 2 || !fresh.Models[0].Enabled || !fresh.Models[1].Enabled {
		t.Fatalf("unconfigured catalog = %+v", fresh)
	}

	saved := Policy{
		Models:   []Model{{ID: "gemini/gemini-3.6-flash", DisplayName: "Fast", Enabled: true}, {ID: "deepseek/retired"}},
		Defaults: map[Purpose]string{PurposeChat: "gemini/gemini-3.6-flash", PurposeSession: "deepseek/retired"},
	}
	got := BuildCatalog(saved, platform)
	if !got.Customized {
		t.Fatal("saved copy must be customized")
	}
	if m := got.Models[0]; m.ID != "gemini/gemini-3.6-flash" || m.DisplayName != "Fast" || !m.Enabled || !m.SupportsVision {
		t.Fatalf("saved row = %+v", m)
	}
	if got.Models[1].Enabled {
		t.Fatal("a model published after the copy must start disabled")
	}
	if len(got.Models) != 2 {
		t.Fatalf("retired model must drop out: %+v", got.Models)
	}
	if got.Defaults[PurposeChat] != "gemini/gemini-3.6-flash" || got.Defaults[PurposeSession] != "" {
		t.Fatalf("defaults = %+v", got.Defaults)
	}
}

func TestBuildCatalog_CustomModelsPreserveOpaqueSuffix(t *testing.T) {
	policy := Policy{Models: []Model{{ID: "custom/org/Model-B", Enabled: false}}, Declared: []string{"org/Model-B", "Model-A"}}
	catalog := BuildCatalog(policy, nil, []string{"org/Model-B", "Model-A"})
	if len(catalog.Models) != 2 || catalog.Models[0].ID != "custom/org/Model-B" || catalog.Models[0].Model != "org/Model-B" || catalog.Models[0].Enabled {
		t.Fatalf("catalog = %+v", catalog)
	}
	if _, found := policy.Find("custom/org/model-b"); policy.Allows("custom/org/Model-B") || found {
		t.Fatalf("custom policy must retain case and slash: %+v", policy)
	}
}

func TestBuildCatalog_DeclaredCustomModelStartsEnabled(t *testing.T) {
	policy := Policy{Models: []Model{{ID: "gemini/gemini-3.6-flash", Enabled: true}}, Declared: []string{"Model-A"}}
	catalog := BuildCatalog(policy, nil, []string{"Model-A"})
	if !catalog.Customized || len(catalog.Models) != 1 || !catalog.Models[0].Enabled {
		t.Fatalf("catalog = %+v", catalog)
	}
	if !policy.Allows("custom/Model-A") || policy.Allows("openai/gpt-5") {
		t.Fatal("a declared custom model is allowed until switched off; platform models stay allowlisted")
	}
}

func TestAllows_CustomModelMustBeDeclared(t *testing.T) {
	for name, policy := range map[string]Policy{
		"full catalog":       {Declared: []string{"Model-A"}},
		"customized catalog": {Models: []Model{{ID: "custom/Model-B", Enabled: true}}, Declared: []string{"Model-A"}},
	} {
		if policy.Allows("custom/Model-B") || policy.Allows("custom/model-a") || !policy.Allows("custom/Model-A") {
			t.Fatalf("%s: only a model the key declares, with its exact id, is allowed", name)
		}
	}
}
