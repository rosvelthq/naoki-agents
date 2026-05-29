// Package evaluation is the driving adapter that turns a queued
// EVALUATION [job.Job] into a run of the evaluation pipeline.
//
// It composes three use cases — process → apply → publish — and maps
// each failure mode onto a terminal log status the pool persists.
// Business logic (what an evaluation does) lives in the use cases; this package
// is pure orchestration so presentation can stay a wiring layer.
package evaluation

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/adapters/workers"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/tracing"
	applyevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/apply"
	evalpayload "naokiagents/service/core/application/usecases/tickets/evaluation/library/payload"
	processevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/process"
	publishevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/publish"
	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/ports/output"
)

// Handler runs the EVALUATION pipeline for a single claimed job.
type Handler struct {
	process     *processevaluation.UseCase
	apply       *applyevaluation.UseCase
	publish     *publishevaluation.UseCase
	log         output.Logger
	tickets     output.TicketRepository
	trackers    output.TicketTrackerRepository
	links       output.VCSRepositoryLinkRepository
	imageBuilds output.RepoImageBuildRepository
}

func New(
	process *processevaluation.UseCase,
	apply *applyevaluation.UseCase,
	publish *publishevaluation.UseCase,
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

// Kind reports the queue kind this handler serves.
func (Handler) Kind() job.Kind { return job.KindEvaluation }

// IsHandleable blocks until every repository linked to the ticket's project
// has a succeeded image build (i.e. NAOKIFILE_EVALUATION completed). Without
// a valid NAOKIFILE per repo the evaluation sandbox can't be prepared.
func (h *Handler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	payload, err := evalpayload.DecodePayload(j.Payload)
	if err != nil {
		return interfaces.WorkerReadyResult{
			Pass: false, Reason: fmt.Sprintf("decode payload: %v", err), BlockKind: interfaces.WorkerBlockCritical,
		}, nil
	}
	ticketIDs := payload.Tickets
	if len(ticketIDs) == 0 {
		return interfaces.WorkerReadyResult{Pass: false, Reason: "payload has no tickets", BlockKind: interfaces.WorkerBlockCritical}, nil
	}

	primary, err := h.tickets.GetByID(ctx, ticketIDs[0])
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	if primary == nil {
		return interfaces.WorkerReadyResult{
			Pass: false, Reason: fmt.Sprintf("ticket %s not found", ticketIDs[0]), BlockKind: interfaces.WorkerBlockCritical,
		}, nil
	}

	tracker, err := h.trackers.GetByID(ctx, primary.TicketTrackerID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	if tracker == nil {
		return interfaces.WorkerReadyResult{
			Pass: false, Reason: fmt.Sprintf("tracker %s not found", primary.TicketTrackerID), BlockKind: interfaces.WorkerBlockCritical,
		}, nil
	}

	repoLinks, err := h.links.ListByProjectWithRepo(ctx, tracker.ProjectID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	if len(repoLinks) == 0 {
		return interfaces.WorkerReadyResult{Pass: false, Reason: "project has no linked repositories", BlockKind: interfaces.WorkerBlockCritical}, nil
	}

	for _, row := range repoLinks {
		build, err := h.imageBuilds.GetLatest(ctx, row.Repository.ID)
		if err != nil {
			return interfaces.WorkerReadyResult{}, err
		}
		if build == nil || build.Status != repoimagebuild.StatusSucceeded || build.Digest == "" {
			return interfaces.WorkerReadyResult{
				Pass:           false,
				Reason:         fmt.Sprintf("no succeeded image build for repo %s", row.Repository.FullName),
				BlockKind:      interfaces.WorkerBlockMinor,
				SnoozeDuration: 30 * time.Second,
			}, nil
		}
	}

	return interfaces.WorkerReadyResult{Pass: true}, nil
}

// Handle executes process → apply → publish, mapping each failure to a
// result the pool can persist:
//
//   - process failure   → return (zero, err). The pool decides retry vs
//     Failed based on [interfaces.IsWorkerCrashClass].
//   - apply / publish failure → classified by [workers.FromEvaluationErrors]
//     (FAILED or UNWORKABLE); apply already landed so we do not retry.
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
	ticketIDs := []string(nil)
	if err == nil {
		ticketIDs = payload.Tickets
	}

	if err != nil {
		return interfaces.WorkerHandlerResult{Status: job.LogStatusFailed, Note: fmt.Sprintf("payload: %v", err)}, nil
	}

	result, err := h.process.Execute(ctx, processevaluation.Command{JobID: j.ID, TicketIDs: ticketIDs})
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}

	var applyErr, pubErr error
	if _, applyErr = h.apply.Execute(ctx, applyevaluation.Command{JobID: j.ID, Result: result}); applyErr != nil {
		// fall through to mapper
	}
	if applyErr == nil {
		_, pubErr = h.publish.Execute(ctx, publishevaluation.Command{JobID: j.ID, Result: result})
	}

	status, note := workers.FromEvaluationErrors(applyErr, pubErr)
	return interfaces.WorkerHandlerResult{Status: status, Note: note}, nil
}
