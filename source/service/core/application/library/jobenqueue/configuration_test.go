package jobenqueue_test

import (
	"testing"

	"naokiagents/service/core/application/library/jobenqueue"
)

func TestOrgScopedKey(t *testing.T) {
	if got := jobenqueue.OrgScopedKey("org-1", "ticket:t-1"); got != "org:org-1:ticket:t-1" {
		t.Fatalf("scoped = %q", got)
	}
	if got := jobenqueue.OrgScopedKey("org-1", "org:org-1:already"); got != "org:org-1:already" {
		t.Fatalf("double scope = %q", got)
	}
	if got := jobenqueue.OrgScopedKey("", "ticket:t-1"); got != "ticket:t-1" {
		t.Fatalf("empty org = %q", got)
	}
}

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
