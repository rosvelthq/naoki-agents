package hatsu

import "testing"

func TestDefaultConfig_CompactionDisabledByDefault(t *testing.T) {
	if got := DefaultConfig().CompactionThresholdBytes; got != 0 {
		t.Fatalf("CompactionThresholdBytes = %d, want 0", got)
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
