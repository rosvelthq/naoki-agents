package email

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/outbound"
	"naokiagents/service/core/ports/output"
)

// Notifier sends one email per resolved address in context audience.
type Notifier struct {
	mailer output.EmailSender
	from   string
}

var _ output.OutboundNotifier = (*Notifier)(nil)

func New(mailer output.EmailSender, from string) *Notifier {
	return &Notifier{mailer: mailer, from: from}
}

func (n *Notifier) Execute(ctx context.Context, scope outbound.Scope, template outbound.Template, payload outbound.Payload) error {
	if n.mailer == nil {
		return nil
	}
	aud, ok := outbound.AudienceFromContext(ctx)
	if !ok || len(aud.Emails) == 0 {
		return nil
	}
	subject, body := emailBody(template, payload)
	var errs []error
	for _, to := range aud.Emails {
		if to == "" {
			continue
		}
		if err := n.mailer.Send(ctx, output.EmailMessage{
			From:    n.from,
			To:      to,
			Subject: subject,
			Text:    body,
		}); err != nil {
			errs = append(errs, fmt.Errorf("send to %s: %w", to, err))
		}
	}
	return errors.Join(errs...)
}

func emailBody(template outbound.Template, payload outbound.Payload) (subject, body string) {
	link := payload["url"]
	reason := payload["reason"]
	if strings.TrimSpace(reason) == "" {
		reason = "—"
	}
	switch template {
	case outbound.TemplateReviewRequested:
		subject = "Naoki: review requested"
		body = fmt.Sprintf("A ticket is ready for review.\n\nTicket: %s\nReason: %s\n", link, reason)
	case outbound.TemplateClarificationNeeded:
		subject = "Naoki: clarification needed"
		body = fmt.Sprintf("A ticket is blocked waiting for clarification.\n\nTicket: %s\nReason: %s\n", link, reason)
	case outbound.TemplateBlockedExternal:
		subject = "Naoki: ticket blocked"
		body = fmt.Sprintf("A ticket is blocked on an external dependency.\n\nTicket: %s\nReason: %s\n", link, reason)
	case outbound.TemplateInvestigationDone:
		subject = "Naoki: investigation complete"
		body = fmt.Sprintf("Investigation complete.\n\nTicket: %s\nReason: %s\n", link, reason)
	default:
		subject = fmt.Sprintf("Naoki: %s", template)
		body = fmt.Sprintf("State: %s/%s/%s\nLink: %s\n",
			payload["status"], payload["substatus"], payload["agentic"], link)
	}
	return subject, body
}
