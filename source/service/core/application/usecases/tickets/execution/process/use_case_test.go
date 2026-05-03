package process

import (
	"testing"

	"naokiagents/service/core/domain/ticketexecution"
)

// TestStatusForReason locks in the loop-stop → terminal-status mapping
// the apply step relies on. If a new StoppedReason lands without a
// dedicated mapping, the default-Failed case keeps the table honest.
func TestStatusForReason(t *testing.T) {
	cases := []struct {
		reason ticketexecution.StoppedReason
		want   ticketexecution.Status
	}{
		{ticketexecution.StoppedReasonDone, ticketexecution.StatusSucceeded},
		{ticketexecution.StoppedReasonGaveUp, ticketexecution.StatusGaveUp},
		{ticketexecution.StoppedReasonCancelled, ticketexecution.StatusAborted},
		{ticketexecution.StoppedReasonBudgetTokens, ticketexecution.StatusFailed},
		{ticketexecution.StoppedReasonStalled, ticketexecution.StatusFailed},
		{ticketexecution.StoppedReasonProviderError, ticketexecution.StatusFailed},
		{ticketexecution.StoppedReasonToolError, ticketexecution.StatusFailed},
		{ticketexecution.StoppedReasonSetupFailed, ticketexecution.StatusFailed},
		{ticketexecution.StoppedReasonNoRepoImage, ticketexecution.StatusFailed},
	}
	for _, c := range cases {
		if got := statusForReason(c.reason); got != c.want {
			t.Errorf("statusForReason(%q) = %q, want %q", c.reason, got, c.want)
		}
	}
}

// TestSplitFullName covers the owner/name parser used to canonicalize
// vcs.Repository.FullName before passing it to the runtime adapter.
func TestSplitFullName(t *testing.T) {
	cases := []struct {
		in        string
		owner     string
		name      string
		shouldErr bool
	}{
		{"acme/cool-repo", "acme", "cool-repo", false},
		{"acme/sub/path", "acme", "sub/path", false}, // SplitN keeps the rest intact
		{"single", "", "", true},
		{"/missing-owner", "", "", true},
		{"missing-name/", "", "", true},
		{"", "", "", true},
	}
	for _, c := range cases {
		o, n, err := splitFullName(c.in)
		if (err != nil) != c.shouldErr {
			t.Errorf("splitFullName(%q): err = %v, shouldErr = %v", c.in, err, c.shouldErr)
			continue
		}
		if c.shouldErr {
			continue
		}
		if o != c.owner || n != c.name {
			t.Errorf("splitFullName(%q) = (%q, %q), want (%q, %q)", c.in, o, n, c.owner, c.name)
		}
	}
}

// TestSanitizeRepoKey confirms slashes are replaced for filesystem safety.
func TestSanitizeRepoKey(t *testing.T) {
	if got := sanitizeRepoKey("acme/cool-repo"); got != "acme__cool-repo" {
		t.Errorf("got %q, want %q", got, "acme__cool-repo")
	}
}

// TestConfig_DefaultsApplied verifies withDefaults fills the zero
// fields the Execute body relies on.
func TestConfig_DefaultsApplied(t *testing.T) {
	c := Config{}.withDefaults()
	if c.CPUCores == 0 || c.MemoryBytes == 0 || c.DiskSizeBytes == 0 || c.SetupTimeout == 0 {
		t.Errorf("defaults not applied: %+v", c)
	}
}
