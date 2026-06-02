package llmregistry

import "testing"

func TestProviderForModel(t *testing.T) {
	cases := map[string]string{
		"":                    "deepseek",
		"gpt-4o":              "openai",
		"o3-mini":             "openai",
		"claude-sonnet-4-6":   "anthropic",
		"gemini-2.0-flash":    "gemini",
		"deepseek-v4-flash":   "deepseek",
	}
	for model, want := range cases {
		if got := ProviderForModel(model); got != want {
			t.Errorf("ProviderForModel(%q) = %q, want %q", model, got, want)
		}
	}
}
