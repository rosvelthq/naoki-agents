package output

import "context"

type EmailMessage struct {
	To      string
	From    string
	Subject string
	HTML    string
	Text    string
}

type EmailSender interface {
	Send(ctx context.Context, msg EmailMessage) error
}
