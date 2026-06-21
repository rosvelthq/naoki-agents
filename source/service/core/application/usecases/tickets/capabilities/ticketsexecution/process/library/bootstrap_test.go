package library

import (
	"testing"

	"naokiagents/service/core/domain/ticketexecution"
)

func TestStatusForReason(t *testing.T) {
	cases := []struct {
		reason ticketexecution.StoppedReason
		want   ticketexecution.Status
	}{
		{ticketexecution.StoppedReasonDone, ticketexecution.StatusSucceeded},
		{ticketexecution.StoppedReasonGaveUp, ticketexecution.StatusGaveUp},
		{ticketexecution.StoppedReasonCancelled, ticketexecution.StatusAborted},
		{ticketexecution.StoppedReasonBudgetTokens, ticketexecution.StatusGaveUp},
		{ticketexecution.StoppedReasonBudgetIterations, ticketexecution.StatusGaveUp},
		{ticketexecution.StoppedReasonBudgetWallClock, ticketexecution.StatusGaveUp},
		{ticketexecution.StoppedReasonStalled, ticketexecution.StatusGaveUp},
		{ticketexecution.StoppedReasonProviderError, ticketexecution.StatusFailed},
		{ticketexecution.StoppedReasonToolError, ticketexecution.StatusFailed},
	}
	for _, c := range cases {
		if got := StatusForReason(c.reason); got != c.want {
			t.Errorf("StatusForReason(%q) = %q, want %q", c.reason, got, c.want)
		}
	}
}

func TestSanitizeRepoKey(t *testing.T) {
	if got := SanitizeRepoKey("acme/cool-repo"); got != "acme__cool-repo" {
		t.Errorf("got %q, want acme__cool-repo", got)
	}
}
