// Package codereview runs the CODE_REVIEW pipeline: process → apply → publish.
package codereview

import (
	"context"
	"fmt"

	"naokiagents/service/adapters/workers"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobresult"
	"naokiagents/service/core/application/library/tracing"
	applycodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/apply"
	codereviewpayload "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/library/payload"
	processcodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/process"
	publishcodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/publish"
	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

type Handler struct {
	process *processcodereview.UseCase
	apply   *applycodereview.UseCase
	publish *publishcodereview.UseCase
	log     output.Logger
}

func New(
	process *processcodereview.UseCase,
	apply *applycodereview.UseCase,
	publish *publishcodereview.UseCase,
) *Handler {
	return &Handler{process: process, apply: apply, publish: publish}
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
	var applyErr, pubErr error
	var applyResp applycodereview.Response
	if applyResp, applyErr = h.apply.Execute(ctx, applyCmd); applyErr == nil {
		_, pubErr = h.publish.Execute(ctx, pubCmd)
	}

	status, note := workers.FromCodeReviewErrors(applyErr, pubErr)
	return interfaces.WorkerHandlerResult{
		Status: status,
		Note:   note,
		Result: jobresult.WithEventID(applyResp.ReviewID),
	}, nil
}
