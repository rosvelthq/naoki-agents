package emailsender

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

type Handler struct {
	mailer output.EmailSender
}

func New(mailer output.EmailSender) *Handler {
	return &Handler{mailer: mailer}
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

	msg := output.EmailMessage{
		To:      p.To,
		From:    p.From,
		Subject: p.Subject,
		HTML:    p.HTML,
		Text:    p.Text,
	}

	if err := h.mailer.Send(ctx, msg); err != nil {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusFailed,
			Note:   fmt.Sprintf("SMTP send to %s: %v", p.To, err),
		}, nil
	}

	return interfaces.WorkerHandlerResult{
		Status: job.LogStatusSucceeded,
		Note:   "sent to " + p.To,
	}, nil
}
