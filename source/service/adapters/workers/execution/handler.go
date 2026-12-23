// Package execution is the driving adapter for TICKETS_EXECUTION:
// process → apply → publish → record.
//
// Spec: docs/source/service/flows/jobs/run-ticket-execution.md
package execution

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/adapters/workers"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobclaim"
	"naokiagents/service/core/application/library/jobresult"
	execpayload "naokiagents/service/core/application/library/ticketeventappend/executed"
	"naokiagents/service/core/application/library/tracing"
	applyexecution "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/apply"
	applyexecutionlib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/apply/library"
	executionpayload "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/library/payload"
	processexecution "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process"
	publishexecution "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/publish"
	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

// Handler runs the EXECUTION pipeline for a single claimed job.
type Handler struct {
	process   *processexecution.UseCase
	apply     *applyexecution.UseCase
	publish   *publishexecution.UseCase
	log       output.Logger
	readiness interfaces.JobReadinessService
}

func New(
	process *processexecution.UseCase,
	apply *applyexecution.UseCase,
	publish *publishexecution.UseCase,
	readiness interfaces.JobReadinessService,
) *Handler {
	return &Handler{
		process:   process,
		apply:     apply,
		publish:   publish,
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

// readinessSnooze matches pool.go ErrBlocked snooze for transient gates.
const readinessSnooze = 5 * time.Minute

func (Handler) Kind() job.Kind { return job.KindExecution }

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
	res, err := h.readiness.ForTicketImageBuilds(ctx, payload.TicketID, interfaces.ImageBuildReadyOpts{
		PendingSnooze: readinessSnooze,
	})
	if err != nil || !res.Pass {
		return res, err
	}
	return h.readiness.ForTicketOpenBlockers(ctx, payload.TicketID, interfaces.BlockerReadyOpts{
		PendingSnooze: readinessSnooze,
	})
}

// Handle executes process → apply → publish → record.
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
		JobID: j.ID, JobLogID: jobclaim.LogID(ctx), TicketID: payload.TicketID, EvaluationRef: payload.EvaluationRef,
	}
	result, err := h.process.Execute(ctx, procCmd)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}

	if result.Attempt.StoppedReason == ticketexecution.StoppedReasonNoRepoImage {
		pipe.Log(domainlog.NewInfo("execution: no repo image — requeueing"))
		return interfaces.WorkerHandlerResult{}, workers.ErrBlocked
	}

	pubRoutes := make([]publishexecution.WorkspacePublishRoute, len(result.PublishRoutes))
	for i, r := range result.PublishRoutes {
		pubRoutes[i] = publishexecution.WorkspacePublishRoute{
			RepositoryID: r.RepositoryID, RepoKey: r.RepoKey,
			BaseBranch: r.BaseBranch, InstallationID: r.InstallationID,
		}
	}
	var applyErr, pubErr, recordErr error
	var recordResp applyexecution.RecordResponse
	var pubResp publishexecution.Response
	if _, applyErr = h.apply.Execute(ctx, applyexecution.Command{
		JobID: j.ID, Attempt: result.Attempt, FinalMessage: result.FinalMessage,
	}); applyErr != nil {
		pipe.Log(domainlog.NewWarn("execution: apply failed", domainlog.Fields("err", applyErr)))
	}
	if applyErr == nil {
		if pubResp, pubErr = h.publish.Execute(ctx, publishexecution.Command{
			JobID: j.ID, Attempt: result.Attempt, Outcomes: result.Outcomes,
			PublishRoutes: pubRoutes, FinalMessage: result.FinalMessage,
		}); pubErr != nil {
			pipe.Log(domainlog.NewWarn("execution: publish failed", domainlog.Fields("err", pubErr)))
		}

		if pubErr == nil {
			pullRequests := make([]execpayload.PullRequestRef, len(pubResp.PRs))
			for i, pr := range pubResp.PRs {
				pullRequests[i] = execpayload.PullRequestRef{
					RepoKey:        pr.RepoKey,
					Number:         pr.Number,
					URL:            pr.URL,
					InstallationID: pr.InstallationID,
				}
			}
			recordResp, recordErr = h.apply.RecordExecutedEvent(ctx, applyexecutionlib.RecordCommand{
				JobID: j.ID, Attempt: result.Attempt, FinalMessage: result.FinalMessage,
				PullRequests: pullRequests,
			})
			if recordErr != nil {
				pipe.Log(domainlog.NewWarn("execution: record event failed", domainlog.Fields("err", recordErr)))
			}
		}
	}

	status, note := workers.FromExecutionAttempt(result.Attempt, result.Outcomes, result.TicketPurpose, result.FinalMessage, applyErr, pubErr)
	if recordErr != nil && applyErr == nil {
		status = job.LogStatusFailed
		if note != "" {
			note += "; "
		}
		note += fmt.Sprintf("record event: %v", recordErr)
	}
	if pubErr != nil {
		note = appendPublishedPullRequests(note, pubResp.PRs)
	}
	if pubResp.PostPublishBlocked && pubErr == nil {
		status = job.LogStatusUnworkable
		note = fmt.Sprintf("PR published; ticket blocked by dependency: %s", pubResp.PostPublishNote)
	}
	return interfaces.WorkerHandlerResult{
		Status: status,
		Note:   note,
		Result: jobresult.WithEventID(recordResp.EventID),
	}, nil
}

// appendPublishedPullRequests names the pull requests a failed publish had
// already created or tried to update, so that whoever reads the failed job can
// check them. Their current state on the provider is not known here.
func appendPublishedPullRequests(note string, prs []publishexecution.PublishedPR) string {
	if len(prs) == 0 {
		return note
	}
	urls := make([]string, len(prs))
	for i, pr := range prs {
		urls[i] = pr.URL
	}
	if note != "" {
		note += "; "
	}
	return note + "pull requests to check: " + strings.Join(urls, ", ")
}
