package gemini

import "testing"

// The dial is per call because the cost of thinking is per call: the same model
// reading one file to change a colour and planning a refactor should not pay
// the same. These pin the resolution rules, which are deliberately fail-soft —
// a bad dial costs a default, never a failed request.
func TestResolveThinkingLevel(t *testing.T) {
	full := ModelCapabilities{ThinkingLevel: "MEDIUM", Levels: []string{"LOW", "MEDIUM", "HIGH"}}

	for _, tc := range []struct {
		name     string
		caps     ModelCapabilities
		override string
		want     string
	}{
		{"sin override manda el default del modelo", full, "", "MEDIUM"},
		{"un override admitido gana", full, "LOW", "LOW"},
		{"el override se normaliza", full, " low ", "LOW"},
		{"un override que el modelo no admite cae al default", full, "EXTREME", "MEDIUM"},
		{
			"sin lista de niveles el override se toma por fe",
			ModelCapabilities{ThinkingLevel: "MEDIUM"},
			"HIGH", "HIGH",
		},
		{
			"un modelo sin razonamiento ignora el dial",
			ModelCapabilities{},
			"HIGH", "HIGH",
		},
		{
			"un modelo sin razonamiento y sin override no manda nada",
			ModelCapabilities{},
			"", "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.caps.resolveThinkingLevel(tc.override); got != tc.want {
				t.Errorf("resolveThinkingLevel(%q) = %q, want %q", tc.override, got, tc.want)
			}
		})
	}
}

// The resolved level has to reach the wire body, not just the helper.
func TestGenerationConfig_PerCallOverrideReachesTheRequest(t *testing.T) {
	c := &Client{caps: StaticCapabilities{
		"m": {ThinkingLevel: "MEDIUM", Levels: []string{"LOW", "MEDIUM", "HIGH"}},
	}}

	cfg := c.generationConfig("m", 0, 0, "LOW")
	if cfg == nil || cfg.ThinkingConfig == nil {
		t.Fatal("expected a thinkingConfig in the request")
	}
	if cfg.ThinkingConfig.ThinkingLevel != "LOW" {
		t.Errorf("thinkingLevel = %q, want LOW", cfg.ThinkingConfig.ThinkingLevel)
	}

	cfg = c.generationConfig("m", 0, 0, "")
	if cfg == nil || cfg.ThinkingConfig == nil || cfg.ThinkingConfig.ThinkingLevel != "MEDIUM" {
		t.Errorf("without an override the model default must stand, got %+v", cfg)
	}

	// A model the catalogue says nothing about, and no override: the request
	// must carry no generation config at all rather than an empty one.
	bare := &Client{caps: StaticCapabilities{}}
	if cfg := bare.generationConfig("unknown", 0, 0, ""); cfg != nil {
		t.Errorf("expected no generationConfig, got %+v", cfg)
	}
}
