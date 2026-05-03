package workers

import (
	"context"
	"errors"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

// ErrBlocked is returned by a handler when the job's prerequisites are
// not yet satisfied (e.g. the repo image has not been built yet). The
// pool re-enqueues the job without writing a terminal row.
var ErrBlocked = errors.New("job blocked on unmet dependency")

// HandlerResult is what a [Handler] returns on a successful (no-error)
// run to tell the [Pool] how to mark the job's terminal row.
//
// Status must be [job.StatusSucceeded] or [job.StatusFailed]; any other
// value is rejected by the pool. Note is free text written into the
// queue row's `note` column — for Succeeded it is informational
// (e.g. "publish: timed out, comment will retry next run"), for Failed
// it is the reason the handler decided not to retry.
type HandlerResult struct {
	Status job.Status
	Note   string
}

// Handler processes one queued [job.Job] of a specific [job.Kind]. The
// implementation is free to use any dependencies it needs — the pool
// only calls Kind() to filter Claim and Handle() to dispatch.
//
// Error semantics:
//
//   - err != nil and [IsCrashClass] true → pool calls Fail (re-enqueue,
//     consumes a retry attempt).
//   - err != nil and not crash-class → pool calls Complete(Failed, err).
//   - err == nil → pool calls Complete(result.Status, result.Note).
//
// Returning ([HandlerResult]{}, [context.Canceled]) (or any wrapped
// context cancellation) makes the pool skip the terminal write — the
// caller assumes the cancel originated from a [output.JobQueue.Cancel]
// that already moved the row to Cancelled.
type Handler interface {
	Kind() job.Kind
	Handle(ctx context.Context, j job.Job) (HandlerResult, error)
}

// IsCrashClass reports whether err represents an infrastructure failure
// that justifies consuming a retry attempt. Tool errors (non-zero exits,
// LLM failures, parser errors) are not crash-class — they are a
// terminal result of running once.
//
// Currently:
//   - [output.ErrRuntimeUnavailable]: container runtime unreachable.
//   - [output.ErrResourceExhausted]: host could not satisfy resource limits.
func IsCrashClass(err error) bool {
	switch {
	case errors.Is(err, output.ErrRuntimeUnavailable):
		return true
	case errors.Is(err, output.ErrResourceExhausted):
		return true
	case errors.Is(err, ErrBlocked):
		return true
	}
	return false
}
