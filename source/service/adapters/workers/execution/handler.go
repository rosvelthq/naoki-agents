// Package execution is the driving adapter for TICKETS_EXECUTION:
// process → apply → publish.
//
// Spec: docs/source/service/flows/jobs/run-ticket-execution.md
package execution

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/adapters/workers"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/tracing"
	applyexecution "naokiagents/service/core/application/usecases/tickets/execution/apply"
	executionpayload "naokiagents/service/core/application/usecases/tickets/execution/library/payload"
	processexecution "naokiagents/service/core/application/usecases/tickets/execution/process"
	publishexecution "naokiagents/service/core/application/usecases/tickets/execution/publish"
	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

// Handler runs the EXECUTION pipeline for a single claimed job.
type Handler struct {
	process     *processexecution.UseCase
	apply       *applyexecution.UseCase
	publish     *publishexecution.UseCase
	log         output.Logger
	tickets     output.TicketRepository
	trackers    output.TicketTrackerRepository
	links       output.VCSRepositoryLinkRepository
	imageBuilds output.RepoImageBuildRepository
}

func New(
	process *processexecution.UseCase,
	apply *applyexecution.UseCase,
	publish *publishexecution.UseCase,
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	imageBuilds output.RepoImageBuildRepository,
) *Handler {
	return &Handler{
		process:     process,
		apply:       apply,
		publish:     publish,
		tickets:     tickets,
		trackers:    trackers,
		links:       links,
		imageBuilds: imageBuilds,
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

// imageBuildSnooze matches pool.go ErrBlocked snooze for NO_REPO_IMAGE races.
const imageBuildSnooze = 5 * time.Minute

func (Handler) Kind() job.Kind { return job.KindExecution }

// IsHandleable blocks until every linked repo has a succeeded image build
// (parity with TICKETS_EVALUATION).
func (h *Handler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	payload, err := executionpayload.DecodePayload(j.Payload)
	if err != nil {
		return interfaces.WorkerReadyResult{
			Pass: false, Reason: fmt.Sprintf("decode payload: %v", err), BlockKind: interfaces.WorkerBlockCritical,
		}, nil
	}
	if payload.TicketID == "" {
		return interfaces.WorkerReadyResult{Pass: false, Reason: "payload has no ticket_id", BlockKind: interfaces.WorkerBlockCritical}, nil
	}

	tk, err := h.tickets.GetByID(ctx, payload.TicketID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	if tk == nil {
		return interfaces.WorkerReadyResult{
			Pass: false, Reason: fmt.Sprintf("ticket %s not found", payload.TicketID), BlockKind: interfaces.WorkerBlockCritical,
		}, nil
	}

	tracker, err := h.trackers.GetByID(ctx, tk.TicketTrackerID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	if tracker == nil {
		return interfaces.WorkerReadyResult{
			Pass: false, Reason: fmt.Sprintf("tracker %s not found", tk.TicketTrackerID), BlockKind: interfaces.WorkerBlockCritical,
		}, nil
	}

	rows, err := h.links.ListByProjectWithRepo(ctx, tracker.ProjectID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	if len(rows) == 0 {
		return interfaces.WorkerReadyResult{
			Pass: false, Reason: "project has no linked repositories", BlockKind: interfaces.WorkerBlockCritical,
		}, nil
	}
	for _, row := range rows {
		build, err := h.imageBuilds.GetLatest(ctx, row.Repository.ID)
		if err != nil {
			return interfaces.WorkerReadyResult{}, err
		}
		if build == nil || build.Status != repoimagebuild.StatusSucceeded || build.Digest == "" {
			return interfaces.WorkerReadyResult{
				Pass:           false,
				Reason:         fmt.Sprintf("no succeeded image build for repo %s", row.Repository.FullName),
				BlockKind:      interfaces.WorkerBlockMinor,
				SnoozeDuration: imageBuildSnooze,
			}, nil
		}
	}

	return interfaces.WorkerReadyResult{Pass: true}, nil
}

// Handle executes process → apply → publish.
func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	ctx = tracing.WithLabels(ctx, "context", "job", "phase", "claim")
	ctx = tracing.WithFields(ctx,
		"job_id", j.ID,
		"kind", string(j.Kind),
		"attempt", j.Attempt,
	)
	pipe := tracing.LoggerFromContext(ctx, h.svcLog())
	pipe.Log(domainlog.NewDebug("execution: job claimed"))

	payload, err := executionpayload.DecodePayload(j.Payload)
	if err != nil {
		return interfaces.WorkerHandlerResult{Status: job.LogStatusFailed, Note: fmt.Sprintf("payload: %v", err)}, nil
	}
	if payload.TicketID == "" {
		return interfaces.WorkerHandlerResult{Status: job.LogStatusFailed, Note: "payload: ticket_id is required"}, nil
	}

	procCmd := processexecution.Command{
		JobID: j.ID, TicketID: payload.TicketID, EvaluationRef: payload.EvaluationRef,
	}
	result, err := h.process.Execute(ctx, procCmd)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}

	if result.Attempt.StoppedReason == ticketexecution.StoppedReasonNoRepoImage {
		pipe.Log(domainlog.NewInfo("execution: no repo image — requeueing"))
		return interfaces.WorkerHandlerResult{}, workers.ErrBlocked
	}

	var applyErr, pubErr error
	if _, applyErr = h.apply.Execute(ctx, applyexecution.Command{JobID: j.ID, Result: result}); applyErr != nil {
		pipe.Log(domainlog.NewWarn("execution: apply failed", domainlog.Fields("err", applyErr)))
	}
	if applyErr == nil {
		if _, pubErr = h.publish.Execute(ctx, publishexecution.Command{JobID: j.ID, Result: result}); pubErr != nil {
			pipe.Log(domainlog.NewWarn("execution: publish failed", domainlog.Fields("err", pubErr)))
		}
	}

	status, note := workers.FromExecutionAttempt(result.Attempt, result.Outcomes, result.TicketPurpose, result.FinalMessage, applyErr, pubErr)
	return interfaces.WorkerHandlerResult{Status: status, Note: note}, nil
}
