package ticket

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/outbound"
	domainticket "naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// Notifier posts a SYSTEM-thread comment on ScopeTicket.
type Notifier struct {
	tickets output.TicketRepository
}

var _ output.OutboundNotifier = (*Notifier)(nil)

func New(tickets output.TicketRepository) *Notifier {
	return &Notifier{tickets: tickets}
}

func (n *Notifier) Execute(ctx context.Context, scope outbound.Scope, template outbound.Template, payload outbound.Payload) error {
	if scope.Kind != outbound.ScopeTicket {
		return nil
	}
	text := ticketComment(template, payload)
	thread, err := n.findOrCreateSystemThread(ctx, scope.Value)
	if err != nil {
		return fmt.Errorf("ticket notifier: %w", err)
	}
	_, _, err = n.tickets.CreateMessage(ctx, domainticket.Message{
		ThreadID: thread.ID,
		Author:   domainticket.AuthorAgent,
		Message:  text,
	})
	if err != nil {
		return fmt.Errorf("ticket notifier: create message: %w", err)
	}
	return nil
}

func ticketComment(template outbound.Template, payload outbound.Payload) string {
	link := payload["url"]
	status := payload["status"]
	agentic := payload["agentic"]
	if strings.TrimSpace(agentic) != "" {
		status = status + " / " + agentic
	}
	switch template {
	case outbound.TemplateReviewRequested:
		return fmt.Sprintf("**Review requested** — status `%s`.\n%s", status, link)
	case outbound.TemplateClarificationNeeded:
		return fmt.Sprintf("**Clarification needed** — status `%s`.\n%s", status, link)
	case outbound.TemplateBlockedExternal:
		return fmt.Sprintf("**Blocked (external)** — status `%s`.\n%s", status, link)
	case outbound.TemplateInvestigationDone:
		return fmt.Sprintf("**Investigation complete** — status `%s`.\n%s", status, link)
	default:
		return fmt.Sprintf("[%s] status `%s`\n%s", template, status, link)
	}
}

func (n *Notifier) findOrCreateSystemThread(ctx context.Context, ticketID string) (domainticket.Thread, error) {
	threads, _, err := n.tickets.ListThreads(ctx, ticketID, 0, 100)
	if err != nil {
		return domainticket.Thread{}, fmt.Errorf("list threads: %w", err)
	}
	for _, th := range threads {
		if th.Type == domainticket.ThreadSystem {
			return th, nil
		}
	}
	t := domainticket.Thread{TicketID: ticketID, Type: domainticket.ThreadSystem}
	id, err := n.tickets.CreateThread(ctx, t)
	if err != nil {
		return domainticket.Thread{}, fmt.Errorf("create thread: %w", err)
	}
	t.ID = id
	return t, nil
}
