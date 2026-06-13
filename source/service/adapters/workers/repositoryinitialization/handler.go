package repositoryinitialization

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	repoinitpayload "naokiagents/service/core/application/usecases/vcs/capabilities/repositoryinitialization/library/payload"
	repoinitprocess "naokiagents/service/core/application/usecases/vcs/capabilities/repositoryinitialization/process"
	"naokiagents/service/core/domain/job"
)

type Handler struct {
	process   *repoinitprocess.UseCase
	broadcast interfaces.BroadcastService
}

func New(process *repoinitprocess.UseCase, broadcast interfaces.BroadcastService) *Handler {
	return &Handler{process: process, broadcast: broadcast}
}

var _ interfaces.WorkerHandler = (*Handler)(nil)

func (Handler) Kind() job.Kind { return job.KindRepositoryInitialization }

func (h *Handler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	if _, err := repoinitpayload.DecodePayload(j.Payload); err != nil {
		return interfaces.WorkerReadyResult{Pass: false, Reason: "bad payload: " + err.Error(), BlockKind: interfaces.WorkerBlockCritical}, nil
	}
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	p, err := repoinitpayload.DecodePayload(j.Payload)
	if err != nil {
		return interfaces.WorkerHandlerResult{Status: job.LogStatusUnworkable, Note: "bad payload: " + err.Error()}, nil
	}

	_ = h.broadcast.Publish(ctx, broadcastutil.ProjectJobClaimed{ProjectID: p.ProjectID, JobID: j.ID, JobKind: string(j.Kind)})

	resp, err := h.process.Execute(ctx, repoinitprocess.Command{JobID: j.ID, Payload: j.Payload})
	if err != nil {
		_ = h.broadcast.Publish(ctx, broadcastutil.ProjectJobFinished{ProjectID: p.ProjectID, JobID: j.ID, JobKind: string(j.Kind), Result: string(job.LogStatusFailed)})
		return interfaces.WorkerHandlerResult{}, err
	}

	_ = h.broadcast.Publish(ctx, broadcastutil.ProjectJobFinished{ProjectID: p.ProjectID, JobID: j.ID, JobKind: string(j.Kind), Result: string(resp.Status)})

	return interfaces.WorkerHandlerResult{Status: resp.Status, Note: resp.Note}, nil
}
