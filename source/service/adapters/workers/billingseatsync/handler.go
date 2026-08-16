package billingseatsync

import (
	"context"
	"strings"

	"naokiagents/service/core/application/interfaces"
	applyseatsync "naokiagents/service/core/application/usecases/billing/capabilities/seatsync/apply"
	"naokiagents/service/core/domain/job"
)

type Handler struct {
	apply *applyseatsync.UseCase
}

func New(apply *applyseatsync.UseCase) *Handler {
	return &Handler{apply: apply}
}

func (h *Handler) Kind() job.Kind { return job.KindBillingSeatSync }

func (h *Handler) IsHandleable(context.Context, job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	p, err := job.UnmarshalBillingSeatSyncPayload(j.Payload)
	if err != nil || strings.TrimSpace(p.OrganizationID) == "" {
		note := "bad payload"
		if err != nil {
			note = "bad payload: " + err.Error()
		}
		return interfaces.WorkerHandlerResult{Status: job.LogStatusUnworkable, Note: note}, nil
	}
	_, err = h.apply.Execute(ctx, applyseatsync.Command{OrganizationID: p.OrganizationID})
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded}, nil
}
