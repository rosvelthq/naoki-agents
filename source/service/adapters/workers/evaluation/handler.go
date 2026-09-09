// Package evaluation is the driving adapter that turns a queued
// EVALUATION [job.Job] into a run of the evaluation pipeline.
//
// It composes process → apply and maps each failure mode onto a terminal
// log status the pool persists. Outcomes live in tkt_events (apply); the
// agent-loop transcript is durable on the SYSTEM thread (parent + replies).
package evaluation

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/adapters/workers"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobclaim"
	"naokiagents/service/core/application/library/jobresult"
	"naokiagents/service/core/application/library/tracing"
	applyevaluation "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/apply"
	evalpayload "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/library/payload"
	processevaluation "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/process"
	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// Handler runs the EVALUATION pipeline for a single claimed job.
type Handler struct {
	process   *processevaluation.UseCase
	apply     *applyevaluation.UseCase
	log       output.Logger
	readiness interfaces.JobReadinessService
}

func New(
	process *processevaluation.UseCase,
	apply *applyevaluation.UseCase,
	readiness interfaces.JobReadinessService,
) *Handler {
	return &Handler{
		process:   process,
		apply:     apply,
		readiness: readiness,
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

var _ interfaces.WorkerHandler = (*Handler)(nil)

// Kind reports the queue kind this handler serves.
func (Handler) Kind() job.Kind { return job.KindEvaluation }

func (h *Handler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	payload, err := evalpayload.DecodePayload(j.Payload)
	if err != nil {
		return interfaces.WorkerReadyResult{
			Pass: false, Reason: fmt.Sprintf("decode payload: %v", err), BlockKind: interfaces.WorkerBlockCritical,
		}, nil
	}
	if len(payload.Tickets) == 0 {
		return interfaces.WorkerReadyResult{Pass: false, Reason: "payload has no tickets", BlockKind: interfaces.WorkerBlockCritical}, nil
	}
	return h.readiness.ForTicketImageBuilds(ctx, payload.Tickets[0], interfaces.ImageBuildReadyOpts{
		PendingSnooze: 30 * time.Second,
	})
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	ctx = tracing.WithLabels(ctx, "context", "job", "phase", "claim")
	ctx = tracing.WithFields(ctx,
		"job_id", j.ID,
		"kind", string(j.Kind),
		"attempt", j.Attempt,
	)
	pipe := tracing.LoggerFromContext(ctx, h.svcLog())
	pipe.Log(domainlog.NewDebug("evaluation: job claimed"))

	payload, err := evalpayload.DecodePayload(j.Payload)
	if err != nil {
		return interfaces.WorkerHandlerResult{Status: job.LogStatusFailed, Note: fmt.Sprintf("payload: %v", err)}, nil
	}

	result, err := h.process.Execute(ctx, processevaluation.Command{
		JobID: j.ID, JobLogID: jobclaim.LogID(ctx), TicketIDs: payload.Tickets,
	})
	if err != nil {
		if len(payload.Tickets) > 0 {
			h.process.ClearEvaluatingOnFailure(ctx, payload.Tickets[0], j.Attempt, j.MaxAttempts, err)
		}
		return interfaces.WorkerHandlerResult{}, err
	}

	applyResp, applyErr := h.apply.Execute(ctx, applyevaluation.Command{
		JobID: j.ID, Tickets: result.Tickets, RepoKeys: result.RepoKeys,
	})
	if applyErr != nil && len(payload.Tickets) > 0 {
		h.process.ClearEvaluatingOnFailure(ctx, payload.Tickets[0], j.Attempt, j.MaxAttempts, applyErr)
	}
	status, note := workers.FromEvaluationErrors(applyErr)
	return interfaces.WorkerHandlerResult{
		Status: status,
		Note:   note,
		Result: jobresult.WithEventIDs(applyResp.EvaluationIDs),
	}, nil
}
