package sendemail

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase sends email from a SEND_EMAIL job payload (SMTP fields only).
type UseCase struct {
	mailer output.EmailSender
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(mailer output.EmailSender) *UseCase {
	return &UseCase{mailer: mailer}
}
