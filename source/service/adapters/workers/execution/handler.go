// Package execution is the driving adapter that turns a queued
// EXECUTION [job.Job] into a run of the execution pipeline:
// process → apply → publish. Mirrors evaluation/handler exactly, with
// one extra detail: process is allowed to return a terminal-Failed
// Result (gate failures, environment errors) and the handler still
// runs apply on it so the audit row lands.
//
// Spec: .context/plan/IP-184/22-flow-workers/12-execution-worker.md
package execution

import (
	"context"
	"fmt"

	"naokiagents/service/adapters/workers"
	exechelpers "naokiagents/service/core/application/usecases/tickets/execution/helpers"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/tracing"
	processevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/process"
	applyexecution "naokiagents/service/core/application/usecases/tickets/execution/apply"
	processexecution "naokiagents/service/core/application/usecases/tickets/execution/process"
	publishexecution "naokiagents/service/core/application/usecases/tickets/execution/publish"
	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

// Handler runs the EXECUTION pipeline for a single claimed job.
type Handler struct {
	process      *processexecution.UseCase
	apply        *applyexecution.UseCase
	publish      *publishexecution.UseCase
	tickets      output.TicketRepository
	log          output.Logger
	broadcastSvc interfaces.BroadcastService
}

func New(
	process *processexecution.UseCase,
	apply *applyexecution.UseCase,
	publish *publishexecution.UseCase,
	tickets output.TicketRepository,
	broadcastSvc interfaces.BroadcastService,
) *Handler {
	return &Handler{
		process:      process,
		apply:        apply,
		publish:      publish,
		tickets:      tickets,
		broadcastSvc: broadcastSvc,
	}
}

// WithLogger sets the base logger for correlation output.
func (h *Handler) WithLogger(l output.Logger) *Handler {
	if l != nil {
		h.log = l
	}
	return h
}

func (h *Handler) svcLog() output.Logger {
	if h.log != nil {
		return h.log
	}
	return output.Discard
}

var _ workers.Handler = (*Handler)(nil)

// Kind reports the queue kind this handler serves.
func (Handler) Kind() job.Kind { return job.KindExecution }

// Handle executes process → apply → publish:
//
//   - bad payload     → terminal Failed; a malformed queue row cannot be
//     fixed by retrying.
//   - process error   → return (zero, err); pool decides retry vs Failed
//     via [workers.IsCrashClass].
//   - apply or publish error → classified by [workers.FromExecutionAttempt]
//     against the strict P1 matrix (FAILED / UNWORKABLE).
func (h *Handler) Handle(ctx context.Context, j job.Job) (workers.HandlerResult, error) {
	ctx = tracing.WithLabels(ctx, "context", "job", "phase", "claim")
	ctx = tracing.WithFields(ctx,
		"job_id", j.ID,
		"kind", string(j.Kind),
		"attempt", j.Attempt,
	)
	pipe := tracing.LoggerFromContext(ctx, h.svcLog())
	pipe.Log(domainlog.NewDebug("execution: job claimed"))

	payload, err := processevaluation.DecodePayload(j.Payload)
	if err != nil {
		return workers.HandlerResult{Status: job.LogStatusFailed, Note: fmt.Sprintf("payload: %v", err)}, nil
	}
	if len(payload.Tickets) != 1 {
		return workers.HandlerResult{Status: job.LogStatusFailed,
			Note: fmt.Sprintf("payload: execution requires exactly one ticket, got %d", len(payload.Tickets))}, nil
	}

	result, err := h.process.Execute(ctx, processexecution.Command{
		JobID:         j.ID,
		TicketID:      payload.Tickets[0],
		EvaluationRef: payload.SummaryRef,
	})
	if err != nil {
		return workers.HandlerResult{}, err
	}

	// No repo image yet — requeue without writing an attempt row so the
	// job stays live until NAOKIFILE_EVALUATION succeeds.
	if result.Attempt.StoppedReason == ticketexecution.StoppedReasonNoRepoImage {
		pipe.Log(domainlog.NewInfo("execution: no repo image — requeueing"))
		return workers.HandlerResult{}, workers.ErrBlocked
	}

	var applyErr, pubErr error
	if _, applyErr = h.apply.Execute(ctx, applyexecution.Command{JobID: j.ID, Result: result}); applyErr != nil {
		// apply errors are always terminal FAILED — no re-run (would
		// duplicate the CODE_REVIEW enqueue); fall through to mapper.
	}
	if applyErr == nil {
		_, pubErr = h.publish.Execute(ctx, publishexecution.Command{JobID: j.ID, Result: result})
		if pubErr == nil {
			h.notifyExecuted(ctx, j.ID, payload.Tickets[0], pipe)
		}
	}

	status, note := workers.FromExecutionAttempt(result.Attempt, result.Outcomes, result.TicketPurpose, result.FinalMessage, applyErr, pubErr)
	return workers.HandlerResult{Status: status, Note: note}, nil
}

// notifyExecuted broadcasts TicketExecuted on the ticket_tracker channel.
// A Realtime outage must never abort a committed job transition.
func (h *Handler) notifyExecuted(ctx context.Context, jobID, ticketID string, log output.Logger) {
	if h.broadcastSvc == nil {
		return
	}
	t, err := h.tickets.GetByID(ctx, ticketID)
	if err != nil {
		log.Log(domainlog.NewWarn(fmt.Sprintf("execution: broadcast lookup ticket %s: %v", ticketID, err)))
		return
	}
	if t == nil {
		log.Log(domainlog.NewWarn(fmt.Sprintf("execution: broadcast ticket %s not found", ticketID)))
		return
	}
	if t.TicketTrackerID == "" {
		log.Log(domainlog.NewWarn(fmt.Sprintf("execution: broadcast ticket %s has no tracker", ticketID)))
		return
	}
	msg := exechelpers.TicketExecuted{Tracker: t.TicketTrackerID, Ticket: ticketID, Job: jobID}
	if err := h.broadcastSvc.Publish(ctx, msg); err != nil {
		log.Log(domainlog.NewWarn(fmt.Sprintf("execution: broadcast TicketExecuted %s: %v", ticketID, err)))
	}
}
