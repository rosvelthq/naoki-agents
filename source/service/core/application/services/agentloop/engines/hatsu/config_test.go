package hatsu

import "testing"

func TestDefaultConfig_CompactionUsesTokens(t *testing.T) {
	if got := DefaultConfig().CompactionThresholdTokens; got != 100_000 {
		t.Fatalf("CompactionThresholdTokens = %d, want 100000", got)
	}
}

func TestDefaultConfig_ReusablePrefixDisabledByDefault(t *testing.T) {
	if DefaultConfig().ReusablePrefix {
		t.Fatal("ReusablePrefix should default to false")
	}
}

func TestConfigWithDefaults_PreservesExplicitReusablePrefix(t *testing.T) {
	cfg := Config{ReusablePrefix: true}.withDefaults()
	if !cfg.ReusablePrefix {
		t.Fatal("expected ReusablePrefix true when explicitly set")
	}
}
