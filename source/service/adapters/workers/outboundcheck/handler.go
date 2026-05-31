// Package outboundcheck handles KindOutboundCheck jobs via the check use case.
package outboundcheck

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	outboundcheck "naokiagents/service/core/application/usecases/outbound/check"
	"naokiagents/service/core/domain/job"
)

type Handler struct {
	check *outboundcheck.UseCase
}

func New(check *outboundcheck.UseCase) *Handler {
	return &Handler{check: check}
}

func (Handler) Kind() job.Kind { return job.KindOutboundCheck }

func (h *Handler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	p, err := job.UnmarshalOutboundCheckPayload(j.Payload)
	if err != nil {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusUnworkable,
			Note:   "bad payload: " + err.Error(),
		}, nil
	}

	resp, err := h.check.Execute(ctx, outboundcheck.Command{Scope: p.Scope})
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return interfaces.WorkerHandlerResult{Status: resp.Status, Note: resp.Note}, nil
}
