package appvars

import "testing"

func TestParseCapabilities_EmptyAndFailSoft(t *testing.T) {
	t.Parallel()
	if got := ParseCapabilities(nil); got.Reasoning != nil || got.Sampling != nil {
		t.Fatalf("nil → %#v", got)
	}
	if got := ParseCapabilities([]byte(`{}`)); got.Reasoning != nil {
		t.Fatalf("{} → %#v", got)
	}
	if got := ParseCapabilities([]byte(`not-json`)); got.Reasoning != nil {
		t.Fatalf("bad json should fail-soft, got %#v", got)
	}
	// Unknown top-level keys ignored (open).
	got := ParseCapabilities([]byte(`{"reasoning":{"levels":["LOW"],"default":"LOW"},"future":true}`))
	if got.ReasoningDefault() != "LOW" {
		t.Fatalf("got %#v", got)
	}
}

func TestValidateCapabilities_ReasoningAndSampling(t *testing.T) {
	t.Parallel()
	ok := ModelCapabilities{
		Reasoning: &ReasoningCaps{Levels: []string{"LOW", "MEDIUM", "HIGH"}, Default: "MEDIUM"},
		Sampling: &SamplingCaps{
			Temperature: &SamplingRange{Min: 0, Max: 2, Default: 1, Decimals: 1},
		},
	}
	if err := ValidateCapabilities(ok); err != nil {
		t.Fatal(err)
	}
	badDefault := ModelCapabilities{
		Reasoning: &ReasoningCaps{Levels: []string{"LOW"}, Default: "HIGH"},
	}
	if err := ValidateCapabilities(badDefault); err == nil {
		t.Fatal("expected default not in levels")
	}
	badDecimals := ModelCapabilities{
		Sampling: &SamplingCaps{Temperature: &SamplingRange{Min: 0, Max: 1, Default: 0.5, Decimals: 3}},
	}
	if err := ValidateCapabilities(badDecimals); err == nil {
		t.Fatal("expected decimals out of range")
	}
}
