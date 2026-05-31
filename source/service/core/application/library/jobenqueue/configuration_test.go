package jobenqueue_test

import (
	"testing"

	"naokiagents/service/core/application/library/jobenqueue"
)

func TestJobConfiguration_Overrides(t *testing.T) {
	cfg := jobenqueue.JobConfiguration{
		CustomIdempotencyKey: "custom",
		CustomMaxAttempts:    5,
	}
	if got := cfg.IdempotencyKeyOrDefaults("default"); got != "custom" {
		t.Fatalf("idem = %q", got)
	}
	if got := cfg.MaxAttemptsOrDefaults(3); got != 5 {
		t.Fatalf("max = %d", got)
	}
}
