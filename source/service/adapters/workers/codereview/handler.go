// Package codereview runs the CODE_REVIEW pipeline: process → apply → publish → finalize.
package codereview

import (
	"context"
	"fmt"

	"naokiagents/service/adapters/workers"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobresult"
	"naokiagents/service/core/application/library/tracing"
	applycodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/apply"
	finalizecodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/finalize"
	codereviewpayload "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/library/payload"
	processcodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/process"
	publishcodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/publish"
	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

type Handler struct {
	process  *processcodereview.UseCase
	apply    *applycodereview.UseCase
	publish  *publishcodereview.UseCase
	finalize *finalizecodereview.UseCase
	log      output.Logger
}

func New(
	process *processcodereview.UseCase,
	apply *applycodereview.UseCase,
	publish *publishcodereview.UseCase,
	finalize *finalizecodereview.UseCase,
) *Handler {
	return &Handler{
		process:  process,
		apply:    apply,
		publish:  publish,
		finalize: finalize,
	}
}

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

func (Handler) Kind() job.Kind { return job.KindCodeReview }

func (h *Handler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	ctx = tracing.WithLabels(ctx, "context", "job", "phase", "claim")
	ctx = tracing.WithFields(ctx, "job_id", j.ID, "kind", string(j.Kind), "attempt", j.Attempt)
	tracing.LoggerFromContext(ctx, h.svcLog()).Log(domainlog.NewDebug("codereview: job claimed"))

	payload, err := codereviewpayload.DecodePayload(j.Payload)
	if err != nil {
		return interfaces.WorkerHandlerResult{Status: job.LogStatusFailed, Note: fmt.Sprintf("payload: %v", err)}, nil
	}

	procCmd := processcodereview.Command{
		JobID: j.ID, InstallationID: payload.InstallationID, RepoFullName: payload.RepoFullName,
		PRNumber: payload.PRNumber, TicketID: payload.TicketID, AttemptID: payload.AttemptID,
	}
	result, err := h.process.Execute(ctx, procCmd)
	if err != nil {
		if payload.TicketID != "" && h.finalize != nil && !interfaces.IsWorkerCrashClass(err) {
			h.logReviewFailedMove(ctx, payload.TicketID, j.ID, "code review process failed")
		}
		return interfaces.WorkerHandlerResult{}, err
	}

	applyCmd := applycodereview.Command{
		JobID: j.ID, TicketID: result.TicketID, AttemptID: result.AttemptID,
		Verdict: result.Verdict, Score: result.Score, Review: result.Output,
	}
	pubCmd := publishcodereview.Command{
		JobID: j.ID, TicketID: result.TicketID, AttemptID: result.AttemptID,
		PRNumber: result.PRNumber, RepoKey: result.RepoKey, InstallationID: result.InstallationID,
		Verdict: result.Verdict, Score: result.Score, Review: result.Output,
	}
	var applyErr, pubErr, finErr error
	var applyResp applycodereview.Response
	var pubResp publishcodereview.Response
	if applyResp, applyErr = h.apply.Execute(ctx, applyCmd); applyErr != nil {
		if result.TicketID != "" && h.finalize != nil {
			h.logReviewFailedMove(ctx, result.TicketID, j.ID, "code review apply failed")
		}
	} else {
		pubResp, pubErr = h.publish.Execute(ctx, pubCmd)
		if pubErr == nil && h.finalize != nil {
			_, finErr = h.finalize.Execute(ctx, finalizecodereview.Command{
				JobID:          j.ID,
				TicketID:       result.TicketID,
				AttemptID:      result.AttemptID,
				Verdict:        result.Verdict,
				MergeAttempted: pubResp.MergeAttempted,
				MergeErr:       pubResp.MergeErr,
				RepoKey:        result.RepoKey,
				PRNumber:       result.PRNumber,
			})
		}
	}

	status, note := workers.FromCodeReviewErrors(applyErr, pubErr, finErr, pubResp.MergeAttempted, pubResp.MergeErr)
	return interfaces.WorkerHandlerResult{
		Status: status,
		Note:   note,
		Result: jobresult.WithEventID(applyResp.ReviewID),
	}, nil
}

func (h *Handler) logReviewFailedMove(ctx context.Context, ticketID, jobID, reason string) {
	if err := h.finalize.MarkReviewFailed(ctx, ticketID, reason); err != nil {
		h.svcLog().Log(domainlog.NewWarn("codereview: mark review failed",
			domainlog.Fields("ticket_id", ticketID, "job_id", jobID, "reason", reason, "err", err.Error())))
	}
}
