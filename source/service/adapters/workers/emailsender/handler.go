package emailsender

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	sendemail "naokiagents/service/core/application/usecases/orchestrator/capabilities/email/send"
	"naokiagents/service/core/domain/job"
)

type Handler struct {
	send *sendemail.UseCase
}

func New(send *sendemail.UseCase) *Handler {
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

	resp, _ := h.send.Execute(ctx, sendemail.Command{
		To:      p.To,
		From:    p.From,
		Subject: p.Subject,
		HTML:    p.HTML,
		Text:    p.Text,
	})

	return interfaces.WorkerHandlerResult{Status: resp.LogStatus, Note: resp.Note}, nil
}
