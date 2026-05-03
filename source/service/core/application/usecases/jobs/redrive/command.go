package redrive

import "naokiagents/service/core/application/interfaces"

// Command is the input to [UseCase.Execute].
type Command struct {
	interfaces.UseCaseBaseCommand

	// JobID is the UUID of the job to redrive. Required.
	JobID string

	// ResetAttempt resets attempt to 0 when true, giving the job a full
	// fresh retry budget. When false the existing attempt count is kept.
	ResetAttempt bool

	// Force allows redriving an UNWORKABLE row. Must never be set by the
	// auto-retry loop — manual operator use only.
	Force bool

	// IncrementRetryCount bumps the retry_count column atomically with the
	// status reset. The auto-redriver passes true; manual callers pass
	// false (default). Never set this from an HTTP handler.
	IncrementRetryCount bool
}

// Response is the output of [UseCase.Execute].
type Response struct {
	interfaces.UseCaseBaseResult
}
