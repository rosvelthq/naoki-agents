package output

import "errors"

// ProviderError wraps an error that originates from an external VCS
// provider (GitHub, GitLab, etc.) — PR creation, branch push, issue
// comment. The worker handler uses [IsProviderError] to distinguish
// provider failures (→ UNWORKABLE, not auto-retried by P2) from
// internal failures (→ FAILED, may auto-retry).
type ProviderError struct{ Err error }

func (e *ProviderError) Error() string { return e.Err.Error() }
func (e *ProviderError) Unwrap() error { return e.Err }

// IsProviderError reports whether err (or any error in its chain) is a
// [*ProviderError].
func IsProviderError(err error) bool {
	var p *ProviderError
	return errors.As(err, &p)
}
