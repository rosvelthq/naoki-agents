package llmregistry

import "testing"

func TestProviderForModel(t *testing.T) {
	cases := map[string]string{
		"":                  "deepseek",
		"gpt-4o":            "openai",
		"o3-mini":           "openai",
		"claude-sonnet-4-6": "anthropic",
		"gemini-2.0-flash":  "gemini",
		"deepseek-v4-flash": "deepseek",
	}
	for model, want := range cases {
		if got := ProviderForModel(model); got != want {
			t.Errorf("ProviderForModel(%q) = %q, want %q", model, got, want)
		}
	}
}

func TestStrictProviderForModel(t *testing.T) {
	t.Parallel()

	cases := []struct {
		model string
		want  string
		ok    bool
	}{
		{model: "openai/gpt-4o", want: "openai", ok: true},
		{model: "deepseek:deepseek-v4-flash", want: "deepseek", ok: true},
		{model: "vertex-us-east1/gemini-3.8-flash", want: "VERTEX_US_EAST1", ok: true},
		{model: "VERTEX-US_EAST1/gemini-3.8-flash", want: "VERTEX_US_EAST1", ok: true},
		{model: "gpt-4o", ok: false},
		{model: "bad prefix/model", ok: false},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.model, func(t *testing.T) {
			t.Parallel()
			got, ok := StrictProviderForModel(tc.model)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("StrictProviderForModel(%q) = (%q, %v), want (%q, %v)", tc.model, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestRouteProviderForModel(t *testing.T) {
	t.Parallel()
	cases := []struct {
		model string
		want  string
		err   bool
	}{
		{model: "openai/gpt-4o", want: "openai"},
		{model: "gpt-4o", want: "openai"},
		{model: "claude-sonnet-4-6", want: "anthropic"},
		{model: "deepseek-v4-pro", want: "deepseek"},
		{model: "gemini-2.0-flash", want: "gemini"},
		{model: "vertex-us-east1/gemini-3.8-flash", want: "VERTEX_US_EAST1"},
		{model: "bad prefix/model", err: true},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.model, func(t *testing.T) {
			t.Parallel()
			got, err := RouteProviderForModel(tc.model)
			if tc.err {
				if err == nil {
					t.Fatalf("RouteProviderForModel(%q) err=nil, want error", tc.model)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("RouteProviderForModel(%q) = (%q, %v), want %q", tc.model, got, err, tc.want)
			}
		})
	}
}

func TestAPIModelID(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"":                                 "",
		"deepseek-v4-flash":                "deepseek-v4-flash",
		"deepseek/deepseek-v4-flash":       "deepseek-v4-flash",
		"deepseek/deepseek-v4-pro/0813":    "deepseek-v4-pro",
		"openai/gpt-4o":                    "gpt-4o",
		"deepseek:deepseek-v4-pro":         "deepseek-v4-pro",
		"vertex-us-east1/gemini-3.8-flash": "gemini-3.8-flash",
	}
	for model, want := range cases {
		model, want := model, want
		t.Run(model, func(t *testing.T) {
			t.Parallel()
			if got := APIModelID(model); got != want {
				t.Fatalf("APIModelID(%q) = %q, want %q", model, got, want)
			}
		})
	}
}

func TestCanonicalConnectionID(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"vertex-us-east1": "VERTEX_US_EAST1",
		"VERTEX-US_EAST1": "VERTEX_US_EAST1",
		"gemini":          "GEMINI",
	}
	for in, want := range cases {
		if got := CanonicalConnectionID(in); got != want {
			t.Errorf("CanonicalConnectionID(%q) = %q, want %q", in, got, want)
		}
	}
}
