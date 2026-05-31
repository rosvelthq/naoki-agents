package emailsender

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	sendinvite "naokiagents/service/core/application/usecases/organizations/members/sendinvite"
	"naokiagents/service/core/domain/job"
)

type Handler struct {
	send *sendinvite.UseCase
}

func New(send *sendinvite.UseCase) *Handler {
	return &Handler{send: send}
}

func (h *Handler) Kind() job.Kind { return job.KindSendEmail }

func (h *Handler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	p, err := job.UnmarshalEmailPayload(j.Payload)
	if err != nil {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusUnworkable,
			Note:   "bad payload: " + err.Error(),
		}, nil
	}

	resp, _ := h.send.Execute(ctx, sendinvite.Command{
		To:      p.To,
		From:    p.From,
		Subject: p.Subject,
		HTML:    p.HTML,
		Text:    p.Text,
	})

	return interfaces.WorkerHandlerResult{Status: resp.LogStatus, Note: resp.Note}, nil
}
