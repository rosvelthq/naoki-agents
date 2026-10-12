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
