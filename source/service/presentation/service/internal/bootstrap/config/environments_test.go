package config

import "testing"

// The key has to be one loadEnvironments actually reads. It used to name an
// aws-lambda duration, and that driver is gone: the assertion would have stayed
// green against a variable nobody parses any more.
func TestLoadEnvironments_RejectsInvalidDuration(t *testing.T) {
	t.Setenv("INTERNAL__ENVIRONMENT__MICROVM__DELETE_TIMEOUT", "eventually")

	if _, err := loadEnvironments(); err == nil {
		t.Fatal("expected invalid duration error")
	}
}
