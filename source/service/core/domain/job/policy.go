package job

import "time"

// RetryPolicy controls scheduled auto-retry for terminal FAILED rows.
// Disabled (zero-value) means the kind is never auto-retried.
type RetryPolicy struct {
	// Max is the ceiling on retry_count. Auto-redriver skips rows where
	// retry_count >= Max. 0 disables auto-retry for this kind.
	Max int
	// Backoff is how long to wait from the failure timestamp before the
	// first (and each subsequent) auto-retry attempt.
	Backoff time.Duration
}

// IsEnabled reports whether this policy allows at least one auto-retry.
func (p RetryPolicy) IsEnabled() bool { return p.Max > 0 }

// Policies is the per-kind auto-retry table. Kinds omitted here default
// to DisabledPolicy (no auto-retry). Adding retries to a new kind is
// one line here — no SQL or migration required.
var Policies = map[Kind]RetryPolicy{
	KindExecution:  {Max: 3, Backoff: 5 * time.Minute},
	KindEvaluation: {Max: 2, Backoff: 1 * time.Minute},
}

// PolicyFor returns the retry policy for k, or a disabled policy when k
// is not listed in [Policies].
func PolicyFor(k Kind) RetryPolicy { return Policies[k] }
