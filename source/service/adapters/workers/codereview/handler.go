// Package codereview is the driving adapter that turns a queued CODE_REVIEW
// [job.Job] into a run of the code-review pipeline: process → apply → publish.
//
// Error semantics:
//   - bad payload     → terminal Failed; malformed rows cannot be fixed by
//     retrying.
//   - process error   → return (zero, err); pool decides retry vs Failed via
//     [workers.IsCrashClass].
//   - apply error     → terminal Failed (duplicate enqueue risk on retry).
//   - publish error   → Succeeded with a note (VCS may be flaky; the audit
//     row and ticket transition are already durable after apply).
package codereview

import (
	"context"
	"fmt"

	"naokiagents/service/adapters/workers"
	applycodereview "naokiagents/service/core/application/usecases/tickets/codereview/apply"
	processcodereview "naokiagents/service/core/application/usecases/tickets/codereview/process"
	publishcodereview "naokiagents/service/core/application/usecases/tickets/codereview/publish"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

// Handler runs the CODE_REVIEW pipeline for a single claimed job.
type Handler struct {
	process *processcodereview.UseCase
	apply   *applycodereview.UseCase
	publish *publishcodereview.UseCase
	log     output.Logger
}

// New constructs the handler. All three use cases are required.
func New(
	process *processcodereview.UseCase,
	apply *applycodereview.UseCase,
	publish *publishcodereview.UseCase,
) *Handler {
	return &Handler{process: process, apply: apply, publish: publish}
}

// WithLogger sets the base logger for correlation output.
func (h *Handler) WithLogger(l output.Logger) *Handler {
	if l != nil {
		h.log = l
	}
	return h
}

var _ workers.Handler = (*Handler)(nil)

// Kind reports the queue kind this handler serves.
func (Handler) Kind() job.Kind { return job.KindCodeReview }

// Handle executes process → apply → publish.
func (h *Handler) Handle(ctx context.Context, j job.Job) (workers.HandlerResult, error) {
	payload, err := processcodereview.DecodePayload(j.Payload)
	if err != nil {
		return workers.HandlerResult{
			Status: job.LogStatusFailed,
			Note:   fmt.Sprintf("payload: %v", err),
		}, nil
	}

	result, err := h.process.Execute(ctx, processcodereview.Command{
		JobID:          j.ID,
		InstallationID: payload.InstallationID,
		RepoFullName:   payload.RepoFullName,
		PRNumber:       payload.PRNumber,
		TicketID:       payload.TicketID,
		AttemptID:      payload.AttemptID,
	})
	if err != nil {
		return workers.HandlerResult{}, err
	}

	if _, err := h.apply.Execute(ctx, applycodereview.Command{JobID: j.ID, Result: result}); err != nil {
		return workers.HandlerResult{
			Status: job.LogStatusFailed,
			Note:   fmt.Sprintf("apply: %v", err),
		}, nil
	}

	if _, err := h.publish.Execute(ctx, publishcodereview.Command{JobID: j.ID, Result: result}); err != nil {
		return workers.HandlerResult{
			Status: job.LogStatusSucceeded,
			Note:   fmt.Sprintf("publish: %v", err),
		}, nil
	}

	return workers.HandlerResult{Status: job.LogStatusSucceeded}, nil
}
