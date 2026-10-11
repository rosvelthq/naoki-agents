package naokifileevaluation

import (
	"context"
	"time"

	"naokiagents/service/core/application/interfaces"
	naokifileeval "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/evaluation"
	evalpayload "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/evaluation/library/payload"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

type Handler struct {
	eval        *naokifileeval.UseCase
	evaluations output.NaokifileEvaluationRepository
}

func New(eval *naokifileeval.UseCase, evaluations output.NaokifileEvaluationRepository) *Handler {
	return &Handler{eval: eval, evaluations: evaluations}
}

var _ interfaces.WorkerHandler = (*Handler)(nil)

func (Handler) Kind() job.Kind { return job.KindNaokifileEvaluation }

func (h *Handler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	payload, _ := evalpayload.DecodePayload(j.Payload)
	lab := h.markRunning(ctx, j, payload)

	resp, err := h.eval.Execute(ctx, naokifileeval.Command{JobID: j.ID, Attempt: j.Attempt, Payload: j.Payload})
	if err != nil {
		h.markTerminal(ctx, lab, naokifile.EvaluationStateFailed, naokifile.PhaseFinalizing, "WORKER_ERROR", err.Error(), "")
		return interfaces.WorkerHandlerResult{}, err
	}
	switch resp.Status {
	case job.LogStatusSucceeded:
		h.markTerminal(ctx, lab, naokifile.EvaluationStateReady, naokifile.PhaseFinalizing, "", resp.Note, resp.LogTail)
	case job.LogStatusUnworkable:
		h.markTerminal(ctx, lab, naokifile.EvaluationStateUnworkable, naokifile.PhaseFinalizing, "UNWORKABLE", resp.Note, resp.LogTail)
	default:
		h.markTerminal(ctx, lab, naokifile.EvaluationStateFailed, naokifile.PhaseFinalizing, "FAILED", resp.Note, resp.LogTail)
	}
	return interfaces.WorkerHandlerResult{Status: resp.Status, Note: resp.Note}, nil
}

func (h *Handler) markRunning(ctx context.Context, j job.Job, payload evalpayload.Payload) *naokifile.Evaluation {
	if h.evaluations == nil || payload.EvaluationID == "" || payload.OrganizationID == "" || payload.ProjectID == "" || payload.RepositoryID == "" {
		return nil
	}
	ev, err := h.evaluations.Get(ctx, payload.OrganizationID, payload.ProjectID, payload.RepositoryID, payload.EvaluationID)
	if err != nil || ev == nil {
		return nil
	}
	now := time.Now().UTC()
	ev.State = naokifile.EvaluationStateRunning
	ev.Phase = naokifile.PhaseBuilding
	ev.JobID = j.ID
	if ev.StartedAt == nil {
		ev.StartedAt = &now
	}
	updated, err := h.evaluations.Transition(ctx, *ev, naokifile.EvaluationStateQueued, ev.Sequence)
	if err != nil {
		return ev
	}
	return updated
}

func (h *Handler) markTerminal(ctx context.Context, lab *naokifile.Evaluation, state naokifile.EvaluationState, phase naokifile.EvaluationPhase, code, summary, logTail string) {
	if h.evaluations == nil || lab == nil {
		return
	}
	now := time.Now().UTC()
	next := *lab
	next.State = state
	next.Phase = phase
	next.ErrorCode = code
	if len(summary) > 500 {
		summary = summary[:500]
	}
	next.ErrorSummary = summary
	// Already redacted upstream (smoke_image_execute); capped to keep the row small.
	if len(logTail) > 16*1024 {
		logTail = logTail[len(logTail)-16*1024:]
	}
	next.LogTail = logTail
	next.FinishedAt = &now
	_, _ = h.evaluations.Transition(ctx, next, lab.State, lab.Sequence)
}
