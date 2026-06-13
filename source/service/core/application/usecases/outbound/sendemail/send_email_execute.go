package sendemail

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.To == "" {
		return Response{
			LogStatus: job.LogStatusUnworkable,
			Note:      "missing recipient",
		}, nil
	}

	msg := output.EmailMessage{
		To:      cmd.To,
		From:    cmd.From,
		Subject: cmd.Subject,
		HTML:    cmd.HTML,
		Text:    cmd.Text,
	}

	if err := uc.mailer.Send(ctx, msg); err != nil {
		return Response{
			LogStatus: job.LogStatusFailed,
			Note:      fmt.Sprintf("SMTP send to %s: %v", cmd.To, err),
		}, nil
	}

	return Response{
		LogStatus: job.LogStatusSucceeded,
		Note:      "sent to " + cmd.To,
	}, nil
}
