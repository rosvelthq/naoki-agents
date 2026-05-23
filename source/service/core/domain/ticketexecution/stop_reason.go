package ticketexecution

// StoppedReason classifies why an execution attempt left RUNNING. It is
// orthogonal to Status: StatusSucceeded pairs with StoppedReasonDone,
// StatusGaveUp pairs with StoppedReasonGaveUp, and StatusFailed /
// StatusAborted pair with the various error / budget / cancel reasons.
type StoppedReason string

const (
	// StoppedReasonDone — the agent emitted a "done" verdict and the
	// loop stopped cleanly with a diff. Pairs with StatusSucceeded.
	StoppedReasonDone StoppedReason = "DONE"

	// StoppedReasonGaveUp — the agent itself emitted a "give_up"
	// verdict. Pairs with StatusGaveUp.
	StoppedReasonGaveUp StoppedReason = "GAVE_UP"

	// StoppedReasonBudgetTokens — the per-attempt token budget was
	// exhausted before the agent reached a verdict.
	StoppedReasonBudgetTokens StoppedReason = "BUDGET_TOKENS"

	// StoppedReasonBudgetIterations — the per-attempt iteration cap
	// was hit before the agent reached a verdict.
	StoppedReasonBudgetIterations StoppedReason = "BUDGET_ITERATIONS"

	// StoppedReasonBudgetWallClock — the per-attempt wall-clock budget
	// was hit before the agent reached a verdict.
	StoppedReasonBudgetWallClock StoppedReason = "BUDGET_WALL_CLOCK"

	// StoppedReasonStalled — the loop detected the agent was no longer
	// making progress (no new tool calls / repeated outputs).
	StoppedReasonStalled StoppedReason = "STALLED"

	// StoppedReasonToolError — a tool returned an error the loop could
	// not recover from.
	StoppedReasonToolError StoppedReason = "TOOL_ERROR"

	// StoppedReasonProviderError — the LLM provider returned a
	// non-retryable error.
	StoppedReasonProviderError StoppedReason = "PROVIDER_ERROR"

	// StoppedReasonSetupFailed — workspace clone, environment boot, or
	// other pre-loop setup failed.
	StoppedReasonSetupFailed StoppedReason = "SETUP_FAILED"

	// StoppedReasonNoRepoImage — there was no usable repo image to run
	// the agent against (build missing or smoke-failed).
	StoppedReasonNoRepoImage StoppedReason = "NO_REPO_IMAGE"

	// StoppedReasonCancelled — the run was cancelled (user-initiated
	// or system shutdown).
	StoppedReasonCancelled StoppedReason = "CANCELLED"
)

// IsValid reports whether r is a recognised stop reason.
func (r StoppedReason) IsValid() bool {
	switch r {
	case StoppedReasonDone, StoppedReasonGaveUp,
		StoppedReasonBudgetTokens, StoppedReasonBudgetIterations, StoppedReasonBudgetWallClock,
		StoppedReasonStalled,
		StoppedReasonToolError, StoppedReasonProviderError,
		StoppedReasonSetupFailed, StoppedReasonNoRepoImage,
		StoppedReasonCancelled:
		return true
	}
	return false
}
