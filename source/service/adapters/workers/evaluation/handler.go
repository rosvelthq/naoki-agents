// Package evaluation is the driving adapter that turns a queued
// EVALUATION [job.Job] into a run of the evaluation pipeline.
//
// It composes three use cases — process → apply → publish — and maps
// each failure mode onto a [workers.HandlerResult] the pool can
// translate into a terminal row. Business logic (what an evaluation
// does) lives in the use cases; this package is pure orchestration so
// presentation can stay a wiring layer.
package evaluation

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/adapters/workers"
	evalhelpers "naokiagents/service/core/application/usecases/tickets/evaluation/helpers"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/tracing"
	applyevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/apply"
	processevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/process"
	publishevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/publish"
	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/ports/output"
)

// Handler runs the EVALUATION pipeline for a single claimed job.
type Handler struct {
	process      *processevaluation.UseCase
	apply        *applyevaluation.UseCase
	publish      *publishevaluation.UseCase
	log          output.Logger
	broadcastSvc interfaces.BroadcastService
	tickets      output.TicketRepository
	trackers     output.TicketTrackerRepository
	links        output.VCSRepositoryLinkRepository
	imageBuilds  output.RepoImageBuildRepository
}

func New(
	process *processevaluation.UseCase,
	apply *applyevaluation.UseCase,
	publish *publishevaluation.UseCase,
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	imageBuilds output.RepoImageBuildRepository,
	broadcastSvc interfaces.BroadcastService,
) *Handler {
	return &Handler{
		process:      process,
		apply:        apply,
		publish:      publish,
		tickets:      tickets,
		trackers:     trackers,
		links:        links,
		imageBuilds:  imageBuilds,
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
func (Handler) Kind() job.Kind { return job.KindEvaluation }

// IsHandleable blocks until every repository linked to the ticket's project
// has a succeeded image build (i.e. NAOKIFILE_EVALUATION completed). Without
// a valid NAOKIFILE per repo the evaluation sandbox can't be prepared.
func (h *Handler) IsHandleable(ctx context.Context, j job.Job) (workers.ReadyResult, error) {
	payload, err := processevaluation.DecodePayload(j.Payload)
	if err != nil {
		return workers.Unworkable(fmt.Sprintf("decode payload: %v", err))
	}
	if len(payload.Tickets) == 0 {
		return workers.Unworkable("payload has no tickets")
	}

	primary, err := h.tickets.GetByID(ctx, payload.Tickets[0])
	if err != nil {
		return workers.ReadyResult{}, err
	}
	if primary == nil {
		return workers.Unworkable(fmt.Sprintf("ticket %s not found", payload.Tickets[0]))
	}

	tracker, err := h.trackers.GetByID(ctx, primary.TicketTrackerID)
	if err != nil {
		return workers.ReadyResult{}, err
	}
	if tracker == nil {
		return workers.Unworkable(fmt.Sprintf("tracker %s not found", primary.TicketTrackerID))
	}

	repoLinks, err := h.links.ListByProjectWithRepo(ctx, tracker.ProjectID)
	if err != nil {
		return workers.ReadyResult{}, err
	}
	if len(repoLinks) == 0 {
		return workers.Unworkable("project has no linked repositories")
	}

	for _, row := range repoLinks {
		build, err := h.imageBuilds.GetLatest(ctx, row.Repository.ID)
		if err != nil {
			return workers.ReadyResult{}, err
		}
		if build == nil || build.Status != repoimagebuild.StatusSucceeded || build.Digest == "" {
			return workers.SnoozeMinor(
				fmt.Sprintf("no succeeded image build for repo %s", row.Repository.FullName),
				30*time.Second,
			)
		}
	}

	return workers.ReadyResult{Pass: true}, nil
}

// Handle executes process → apply → publish, mapping each failure to a
// result the pool can persist:
//
//   - process failure   → return (zero, err). The pool decides retry vs
//     Failed based on [workers.IsCrashClass].
//   - apply / publish failure → classified by [workers.FromEvaluationErrors]
//     (FAILED or UNWORKABLE); apply already landed so we do not retry.
func (h *Handler) Handle(ctx context.Context, j job.Job) (workers.HandlerResult, error) {
	ctx = tracing.WithLabels(ctx, "context", "job", "phase", "claim")
	ctx = tracing.WithFields(ctx,
		"job_id", j.ID,
		"kind", string(j.Kind),
		"attempt", j.Attempt,
	)
	pipe := tracing.LoggerFromContext(ctx, h.svcLog())
	pipe.Log(domainlog.NewDebug("evaluation: job claimed"))

	payload, err := processevaluation.DecodePayload(j.Payload)
	if err != nil {
		return workers.HandlerResult{Status: job.LogStatusFailed, Note: fmt.Sprintf("payload: %v", err)}, nil
	}
	result, err := h.process.Execute(ctx, processevaluation.Command{
		JobID:     j.ID,
		TicketIDs: payload.Tickets,
	})
	if err != nil {
		return workers.HandlerResult{}, err
	}

	var applyErr, pubErr error
	if _, applyErr = h.apply.Execute(ctx, applyevaluation.Command{JobID: j.ID, Result: result}); applyErr != nil {
		// fall through to mapper
	}
	if applyErr == nil {
		_, pubErr = h.publish.Execute(ctx, publishevaluation.Command{JobID: j.ID, Result: result})
		if pubErr == nil {
			h.notifyEvaluated(ctx, j.ID, payload.Tickets, pipe)
		}
	}

	status, note := workers.FromEvaluationErrors(applyErr, pubErr)
	return workers.HandlerResult{Status: status, Note: note}, nil
}

// notifyEvaluated broadcasts TicketEvaluated best-effort for each ticket.
// A Realtime outage must never abort a committed job transition.
func (h *Handler) notifyEvaluated(ctx context.Context, jobID string, ticketIDs []string, log output.Logger) {
	if h.broadcastSvc == nil {
		return
	}
	for _, id := range ticketIDs {
		t, err := h.tickets.GetByID(ctx, id)
		if err != nil {
			log.Log(domainlog.NewWarn(fmt.Sprintf("evaluation: broadcast lookup ticket %s: %v", id, err)))
			continue
		}
		if t == nil {
			log.Log(domainlog.NewWarn(fmt.Sprintf("evaluation: broadcast ticket %s not found", id)))
			continue
		}
		if t.TicketTrackerID == "" {
			log.Log(domainlog.NewWarn(fmt.Sprintf("evaluation: broadcast ticket %s has no tracker", id)))
			continue
		}
		msg := evalhelpers.TicketEvaluated{Tracker: t.TicketTrackerID, Ticket: id, Job: jobID}
		if err := h.broadcastSvc.Publish(ctx, msg); err != nil {
			log.Log(domainlog.NewWarn(fmt.Sprintf("evaluation: broadcast TicketEvaluated %s: %v", id, err)))
		}
	}
}
