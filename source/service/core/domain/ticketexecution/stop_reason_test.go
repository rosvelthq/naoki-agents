package ticketexecution_test

import (
	"testing"

	"naokiagents/service/core/domain/ticketexecution"
)

func TestStoppedReasonIsValid(t *testing.T) {
	all := []ticketexecution.StoppedReason{
		ticketexecution.StoppedReasonDone,
		ticketexecution.StoppedReasonGaveUp,
		ticketexecution.StoppedReasonBudgetTokens,
		ticketexecution.StoppedReasonBudgetIterations,
		ticketexecution.StoppedReasonBudgetWallClock,
		ticketexecution.StoppedReasonStalled,
		ticketexecution.StoppedReasonToolError,
		ticketexecution.StoppedReasonProviderError,
		ticketexecution.StoppedReasonSetupFailed,
		ticketexecution.StoppedReasonNoRepoImage,
		ticketexecution.StoppedReasonCancelled,
	}
	for _, r := range all {
		if !r.IsValid() {
			t.Errorf("StoppedReason(%q).IsValid() = false, want true", r)
		}
	}
	for _, r := range []ticketexecution.StoppedReason{"", "OTHER"} {
		if r.IsValid() {
			t.Errorf("StoppedReason(%q).IsValid() = true, want false", r)
		}
	}
}
