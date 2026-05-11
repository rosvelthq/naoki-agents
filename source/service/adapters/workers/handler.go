package workers

import (
	"context"
	"errors"
	"time"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

// ErrBlocked is deprecated — handlers should implement [IsHandleable] instead.
// Kept temporarily for handlers that have not yet migrated.
var ErrBlocked = errors.New("job blocked on unmet dependency")

// HandlerResult is what a [Handler] returns on a successful (no-error)
// run to tell the [Pool] how to mark the job's log row.
//
// Status must be a [job.LogStatus]; the pool writes FINISHED on the job
// and the given status on the log row. Note is free text written into
// the log row's `note` column.
type HandlerResult struct {
	Status job.LogStatus
	Note   string
}

// Handler processes one queued [job.Job] of a specific [job.Kind]. The
// implementation is free to use any dependencies it needs — the pool
// only calls Kind() to filter Claim and Handle() to dispatch.
//
// Error semantics:
//
//   - err != nil and [IsCrashClass] true → pool calls Fail (returns to
//     QUEUED, consumes a retry attempt).
//   - err != nil and not crash-class → pool calls Complete(Failed, err).
//   - err == nil → pool calls Complete(result.Status, result.Note).
//
// Returning ([HandlerResult]{}, [context.Canceled]) (or any wrapped
// context cancellation) makes the pool skip the terminal write — the
// caller assumes the cancel originated from a [output.JobQueue.Cancel]
// that already moved the row to FINISHED.
type Handler interface {
	Kind() job.Kind
	Handle(ctx context.Context, j job.Job) (HandlerResult, error)
}

// IsHandleable is an optional extension of [Handler]. Handlers that
// implement it get a pre-check after Claim, before Handle. Jobs whose
// prerequisites aren't met are snoozed (minor block) or marked
// unworkable (permanent block) without consuming a retry attempt.
type IsHandleable interface {
	IsHandleable(ctx context.Context, j job.Job) (ReadyResult, error)
}

// BlockKind classifies why a job isn't ready.
type BlockKind int

const (
	BlockMinor    BlockKind = iota // → SNOOZED, retry after snooze duration
	BlockCritical                  // → UNWORKABLE, terminal
)

// ReadyResult is returned by [IsHandleable.IsHandleable].
type ReadyResult struct {
	Pass      bool
	Reason    string
	BlockKind BlockKind
	// SnoozeDuration is the backoff before re-claim. Only meaningful
	// when Pass==false and BlockKind is BlockMinor.
	SnoozeDuration time.Duration
}

// SnoozeMinor returns a ReadyResult that tells the pool to snooze the job.
func SnoozeMinor(reason string, backoff time.Duration) (ReadyResult, error) {
	return ReadyResult{Pass: false, Reason: reason, BlockKind: BlockMinor, SnoozeDuration: backoff}, nil
}

// Unworkable returns a ReadyResult that tells the pool to mark the job
// UNWORKABLE (terminal, no retry).
func Unworkable(reason string) (ReadyResult, error) {
	return ReadyResult{Pass: false, Reason: reason, BlockKind: BlockCritical}, nil
}

// IsCrashClass reports whether err represents an infrastructure failure
// that justifies consuming a retry attempt. Tool errors (non-zero exits,
// LLM failures, parser errors) are not crash-class — they are a
// terminal result of running once.
func IsCrashClass(err error) bool {
	switch {
	case errors.Is(err, output.ErrRuntimeUnavailable):
		return true
	case errors.Is(err, output.ErrResourceExhausted):
		return true
	case errors.Is(err, output.ErrInfrastructure):
		return true
	}
	return false
}
